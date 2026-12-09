import { Buffer } from 'node:buffer';
import { randomUUID } from 'node:crypto';
import {
  type APIRequestContext,
  type APIResponse,
  test as base,
  expect,
  type Page,
} from '@playwright/test';
import { appURL, fixtureURL, rssURL } from './env';
import { createFeed } from './records';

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

const hasScriptID = (script: unknown): script is { id: string } =>
  typeof script === 'object' &&
  script !== null &&
  'id' in script &&
  typeof script.id === 'string';

// Created paused so the scheduler never publishes it; e2e checks the
// unpublished route, published output is covered by Go scenario tests.
const createProtectedScript = async (
  page: Page,
  request: APIRequestContext,
  feedID: string
) => {
  const response = await request.post('/api/scripts', {
    headers: { Origin: appURL },
    data: {
      name: `受保护的脚本 ${randomUUID()}`,
      code: scriptCode,
      feed_ids: [feedID],
      status: 'paused',
    },
  });
  await expect(response).toBeOK();
  const script: unknown = await response.json();
  if (!hasScriptID(script)) {
    throw new Error('Script was created without an ID');
  }

  await page.goto(`/scripts/${script.id}`);
  await page.getByRole('tab', { name: '设置', exact: true }).click();
  await page
    .getByRole('switch', { name: protectionLabel, exact: true })
    .check();
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await expect(
    page.getByRole('img', { name: protectionLabel, exact: true })
  ).toBeVisible();

  return script.id;
};

const test = base.extend<{
  reader: APIRequestContext;
  outputURL: string;
}>({
  reader: async ({ playwright }, use) => {
    const reader = await playwright.request.newContext({
      baseURL: rssURL,
      storageState: undefined,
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
    const feedID = await createFeed(
      request,
      `验证订阅源 ${randomUUID()}`,
      'rss.xml'
    );
    const scriptID = await createProtectedScript(page, request, feedID);
    await use(`${rssURL}/rss/${scriptID}.xml`);
  },
});

const basicHeaders = (password: string) => ({
  Authorization: `Basic ${Buffer.from(`${username}:${password}`).toString('base64')}`,
});

const expectChallenge = (response: APIResponse) => {
  expect(response.status()).toBe(401);
  expect(response.headers()['www-authenticate']).toBe(
    'Basic realm="Moonfeed", charset="UTF-8"'
  );
};

const expectUnpublished = (response: APIResponse) => {
  expect(response.status()).toBe(404);
};

test.describe('Protected output before any success', () => {
  test('Protected output challenges missing or wrong credentials', async ({
    outputURL,
    reader,
  }) => {
    expectChallenge(await reader.get(outputURL));
    expectChallenge(
      await reader.get(outputURL, { headers: basicHeaders('wrong-password') })
    );
  });

  test('Protected output accepts configured Basic credentials', async ({
    outputURL,
    page,
    reader,
  }) => {
    expectUnpublished(
      await reader.get(outputURL, { headers: basicHeaders(initialPassword) })
    );

    await test.step('Rotate the password and verify both credentials', async () => {
      await saveCredentials(page, rotatedPassword);
      expectChallenge(
        await reader.get(outputURL, { headers: basicHeaders(initialPassword) })
      );
      expectUnpublished(
        await reader.get(outputURL, { headers: basicHeaders(rotatedPassword) })
      );
    });
  });

  test('Protected output rejects an admin session cookie', async ({
    outputURL,
    reader,
    request,
  }) => {
    const { cookies } = await request.storageState();
    const session = cookies.find(({ name }) => name === 'moonfeed_session');
    if (!session?.value) {
      throw new Error('Expected a stored admin session cookie');
    }

    expectChallenge(
      await reader.get(outputURL, {
        headers: { Cookie: `${session.name}=${session.value}` },
      })
    );
  });
});
