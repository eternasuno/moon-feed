import { type APIRequestContext, expect, type Page } from '@playwright/test';
import type { ScriptInput } from '../src/api/types';
import { appURL, fixtureURL } from './env';

const hasCreatedID = (record: unknown): record is { id: string } =>
  typeof record === 'object' &&
  record !== null &&
  'id' in record &&
  typeof record.id === 'string';

export const createdID = (record: unknown, description: string) => {
  if (!hasCreatedID(record)) {
    throw new Error(`${description} was created without a string ID`);
  }

  return record.id;
};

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

  return createdID(await response.json(), `Feed ${name}`);
};

export const createScript = async (
  request: APIRequestContext,
  data: Pick<ScriptInput, 'name' | 'code' | 'status' | 'auth_required'> &
    Partial<Pick<ScriptInput, 'feed_ids'>>
) => {
  const response = await request.post('/api/scripts', {
    headers: { Origin: appURL },
    data,
  });
  await expect(response).toBeOK();

  return createdID(await response.json(), `Script ${data.name}`);
};

export const openNewScript = async (page: Page, name: string) => {
  await page.goto('/');
  await page
    .locator('header')
    .getByRole('link', { name: '新建脚本', exact: true })
    .click();
  await page.getByRole('tab', { name: '设置', exact: true }).click();
  await page.getByRole('textbox', { name: '脚本名称', exact: true }).fill(name);
};

export const enterCode = async (page: Page, code: string) => {
  await page.getByRole('tab', { name: '代码', exact: true }).click();
  const editor = page.getByRole('textbox', { name: 'Lua 脚本', exact: true });
  await editor.press('ControlOrMeta+a');
  await page.keyboard.insertText(code);
};

export const runDraft = async (page: Page, code: string) => {
  await enterCode(page, code);
  await page.getByRole('button', { name: '试运行', exact: true }).click();
};
