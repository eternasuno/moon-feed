import { Buffer } from 'node:buffer';
import { randomUUID } from 'node:crypto';
import {
  type APIRequestContext,
  type APIResponse,
  test as base,
  expect,
  type Page,
} from '@playwright/test';
import { appURL, fixtureURL } from './env';
import { createScript } from './records';

const username = 'reader';
const initialPassword = 'e2e-rss-reader-password';
const rotatedPassword = 'e2e-rss-rotated-password';
const protectionLabel = '访问输出需验证身份';
const scriptCode = `return {
  title = '受保护的订阅源', link = '${fixtureURL}', description = '', items = {}
}`;

const saveCredentials = async (page: Page, password: string) => {
  await page.getByRole('link', { name: '设置', exact: true }).click();
  await page.getByRole('tab', { name: '输出访问验证', exact: true }).click();
  await page
    .getByRole('textbox', { name: '用户名', exact: true })
    .fill(username);
  await page.getByLabel('密码', { exact: true }).fill(password);
  await page.getByRole('button', { name: '保存设置', exact: true }).click();
  await expect(page.getByText('设置已保存。', { exact: true })).toBeVisible();
};

// Created paused so the scheduler never publishes it; e2e checks the
// unpublished route, published output is covered by Go scenario tests.
const createProtectedScript = async (
  page: Page,
  request: APIRequestContext
) => {
  const scriptID = await createScript(request, {
    name: `受保护的脚本 ${randomUUID()}`,
    code: scriptCode,
    status: 'paused',
  });
  await page.goto(`/scripts/${scriptID}`);
  await page.getByRole('tab', { name: '设置', exact: true }).click();
  await page
    .getByRole('switch', { name: protectionLabel, exact: true })
    .check();
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await expect(
    page.getByRole('img', { name: protectionLabel, exact: true })
  ).toBeVisible();

  return scriptID;
};

const test = base.extend<{
  reader: APIRequestContext;
  outputURL: string;
}>({
  reader: async ({ playwright }, use) => {
    const reader = await playwright.request.newContext({
      baseURL: appURL,
      storageState: { cookies: [], origins: [] },
      maxRedirects: 0,
    });
    try {
      expect((await reader.storageState()).cookies).toEqual([]);
      await use(reader);
    } finally {
      await reader.dispose();
    }
  },
  outputURL: async ({ page, request }, use) => {
    await page.goto('/');
    await saveCredentials(page, initialPassword);
    const scriptID = await createProtectedScript(page, request);
    await use(`${appURL}/rss/${scriptID}.xml`);
  },
});

const basicHeaders = (password: string) => ({
  Authorization: `Basic ${Buffer.from(`${username}:${password}`).toString('base64')}`,
});

const expectUnauthorized = (response: APIResponse) => {
  expect(response.status()).toBe(401);
};

const expectUnpublished = (response: APIResponse) => {
  expect(response.status()).toBe(404);
};

test('Protected output before any success requires valid Basic credentials', async ({
  outputURL,
  page,
  reader,
  request,
}) => {
  await test.step('Reject anonymous requests', async () => {
    expectUnauthorized(await reader.get(outputURL));
  });

  await test.step('Reject the wrong password', async () => {
    expectUnauthorized(
      await reader.get(outputURL, { headers: basicHeaders('wrong-password') })
    );
  });

  await test.step('Reject an admin session cookie without Basic credentials', async () => {
    const { cookies } = await request.storageState();
    const session = cookies.find(({ name }) => name === 'moonfeed_session');
    if (!session?.value) {
      throw new Error('Expected a stored admin session cookie');
    }

    expectUnauthorized(
      await reader.get(outputURL, {
        headers: { Cookie: `${session.name}=${session.value}` },
      })
    );
  });

  await test.step('Accept valid Basic credentials and return the unpublished 404', async () => {
    expectUnpublished(
      await reader.get(outputURL, { headers: basicHeaders(initialPassword) })
    );
  });

  await test.step('Rotate the password and verify both credentials', async () => {
    await saveCredentials(page, rotatedPassword);
    expectUnauthorized(
      await reader.get(outputURL, { headers: basicHeaders(initialPassword) })
    );
    expectUnpublished(
      await reader.get(outputURL, { headers: basicHeaders(rotatedPassword) })
    );
  });
});
