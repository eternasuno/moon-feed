import { type APIRequestContext, expect, type Page } from '@playwright/test';
import { appURL, fixtureURL } from './env';

const hasFeedID = (feed: unknown): feed is { id: string } =>
  typeof feed === 'object' &&
  feed !== null &&
  'id' in feed &&
  typeof feed.id === 'string';

export const createFeed = async (
  request: APIRequestContext,
  name: string,
  fixture: 'rss.xml' | 'atom.xml'
) => {
  const response = await request.post('/api/feeds', {
    headers: { Origin: appURL },
    data: { name, url: `${fixtureURL}/${fixture}` },
  });
  await expect(response).toBeOK();
  const feed: unknown = await response.json();
  if (!hasFeedID(feed)) {
    throw new Error(`Feed ${name} was created without an ID`);
  }

  return feed.id;
};

export const openNewScript = async (page: Page, name: string) => {
  await page.goto('/');
  await page.getByRole('link', { name: '新建脚本' }).click();
  await page.getByRole('textbox', { name: '脚本名称' }).fill(name);
};

export const enterCode = async (page: Page, code: string) => {
  const editor = page.getByRole('textbox', { name: 'Lua 脚本' });
  await editor.press('ControlOrMeta+a');
  await page.keyboard.insertText(code);
};
