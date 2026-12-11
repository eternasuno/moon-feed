import { randomUUID } from 'node:crypto';
import {
  type APIRequestContext,
  expect,
  type Page,
  test,
} from '@playwright/test';
import { appURL, fixtureURL } from './env';
import { createFeed } from './records';

const apiURL = `${appURL}/external/api/v1/`;

const trialCode = `local feed = ctx.feeds()[1]
local item = feed.items[1]
return {
  title = 'API 试运行', link = '${fixtureURL}', description = '',
  items = {{
    guid = item.id, title = item.title, link = item.link,
    description = item.description, pubDate = item.pub_date,
  }},
}`;

const createToken = async (page: Page, name: string) => {
  await page
    .getByRole('main')
    .locator('header')
    .getByRole('button', { name: '创建令牌', exact: true })
    .click();
  const editor = page.getByRole('dialog', { name: '创建令牌', exact: true });
  await editor.getByRole('textbox', { name: '名称', exact: true }).fill(name);
  await expect(
    editor.getByRole('radio', { name: '1 天后', exact: true })
  ).toBeChecked();
  await editor.getByRole('button', { name: '创建令牌', exact: true }).click();

  const result = page.getByRole('dialog', {
    name: '令牌已创建。',
    exact: true,
  });
  const token = await result
    .getByRole('textbox', { name: '令牌', exact: true })
    .inputValue();
  expect(token.startsWith('mft_')).toBe(true);
  await result.getByRole('button', { name: '完成', exact: true }).click();
  await expect(result).toHaveCount(0);
  await expect(page.getByRole('heading', { name, exact: true })).toBeVisible();
  await expect(page.getByRole('main')).not.toContainText(token);

  return token;
};

const expectTrialWithFeed = async (
  api: APIRequestContext,
  feedID: string,
  feedName: string
) => {
  const feeds = await api.get('feeds');
  expect(feeds.status()).toBe(200);
  expect(await feeds.json()).toEqual(
    expect.arrayContaining([
      expect.objectContaining({ id: feedID, name: feedName }),
    ])
  );

  const trial = await api.post('trial', {
    data: { code: trialCode, feed_ids: [feedID] },
  });
  expect(trial.status()).toBe(200);
  expect(await trial.json()).toMatchObject({
    ok: true,
    feed: { items: [{ title: 'RSS 新闻条目' }] },
  });
};

const manageScript = async (
  api: APIRequestContext,
  page: Page,
  feedID: string
) => {
  const name = `API 脚本 ${randomUUID()}`;
  const created = await api.post('scripts', {
    data: { name, code: trialCode, feed_ids: [feedID], status: 'paused' },
  });
  expect(created.status()).toBe(201);
  const script: unknown = await created.json();
  if (typeof script !== 'object' || script === null || !('id' in script)) {
    throw new Error('Expected the created script to have an ID');
  }

  expect(typeof script.id).toBe('string');
  const path = `scripts/${script.id}`;
  await page.goto('/');
  const link = page.getByRole('link', { name, exact: true });
  await expect(link).toBeVisible();
  await expect(link).toHaveAttribute('href', `/${path}`);

  const detail = await api.get(path);
  expect(detail.status()).toBe(200);
  expect(await detail.json()).toMatchObject({ code: trialCode });

  const code = trialCode.replace('API 试运行', 'API 更新');
  const updated = await api.patch(path, { data: { code } });
  expect(updated.status()).toBe(200);
  const saved = await api.get(path);
  expect(saved.status()).toBe(200);
  expect(await saved.json()).toMatchObject({ code });

  const scripts = await api.get('scripts');
  expect(scripts.status()).toBe(200);
  expect(await scripts.json()).toEqual(
    expect.arrayContaining([expect.objectContaining({ id: script.id, name })])
  );
};

test('A token manages scripts like the UI', async ({
  page,
  playwright,
  request,
}) => {
  await page.goto('/');
  await page.getByRole('link', { name: 'API 令牌', exact: true }).click();
  await expect(page).toHaveURL('/tokens');
  await page.getByRole('button', { name: 'API 文档', exact: true }).click();
  const docs = page.getByRole('dialog', { name: 'API 文档', exact: true });
  await expect(
    docs.getByRole('heading', { name: 'Moonfeed external API', exact: true })
  ).toBeVisible();
  await docs.getByRole('button', { name: '关闭', exact: true }).click();
  await expect(docs).toBeHidden();

  const token = await createToken(page, `脚本管理令牌 ${randomUUID()}`);
  const api = await playwright.request.newContext({
    baseURL: apiURL,
    storageState: { cookies: [], origins: [] },
    extraHTTPHeaders: { Authorization: `Bearer ${token}` },
  });
  try {
    const scriptDocs = await api.get('script-docs');
    expect(scriptDocs.status()).toBe(200);
    expect(scriptDocs.headers()['content-type']).toContain('text/markdown');
    expect(await scriptDocs.text()).toContain('# Writing a Moonfeed script');

    const feedName = `API 订阅源 ${randomUUID()}`;
    const feedID = await createFeed(request, feedName, 'rss.xml');
    await expectTrialWithFeed(api, feedID, feedName);
    await manageScript(api, page, feedID);
  } finally {
    await api.dispose();
  }
});

test('Deleting a token takes effect immediately', async ({
  page,
  playwright,
}) => {
  await page.goto('/tokens');
  const name = `待删除令牌 ${randomUUID()}`;
  const token = await createToken(page, name);
  const api = await playwright.request.newContext({
    baseURL: apiURL,
    storageState: { cookies: [], origins: [] },
    extraHTTPHeaders: { Authorization: `Bearer ${token}` },
  });
  try {
    expect((await api.get('scripts')).status()).toBe(200);

    await page
      .getByRole('button', { name: `删除「${name}」`, exact: true })
      .click();
    const dialog = page.getByRole('dialog', {
      name: `删除“${name}”？`,
      exact: true,
    });
    await dialog.getByRole('button', { name: '删除', exact: true }).click();
    await expect(dialog).toBeHidden();
    expect((await api.get('scripts')).status()).toBe(401);
  } finally {
    await api.dispose();
  }
});
