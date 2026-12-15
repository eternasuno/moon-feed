import {
  type APIRequestContext,
  test as base,
  expect,
  type Locator,
  type Page,
} from '@playwright/test';
import type { ScriptInput } from '../src/api/types';
import { appURL, fixtureURL } from './env';

export const test = base.extend<{ reader: APIRequestContext }>({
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
});

export const openDeleteDialog = async (page: Page, name: string) => {
  await page
    .getByRole('button', { name: `删除「${name}」`, exact: true })
    .click();
  return page.getByRole('dialog', {
    name: `删除“${name}”？`,
    exact: true,
  });
};

export const confirmDelete = async (dialog: Locator) => {
  await dialog.getByRole('button', { name: '删除', exact: true }).click();
  await expect(dialog).toBeHidden();
};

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
  await page.getByRole('button', { name: '新建脚本', exact: true }).click();
  await expect(page).toHaveURL(/\/scripts\/[\da-f-]{36}$/);
  const input = page.getByRole('textbox', { name: '脚本名称', exact: true });
  await expect(input).toHaveValue('未命名脚本');
  await input.fill(name);
};

export const openSettings = async (page: Page) => {
  await page.getByRole('button', { name: '设置', exact: true }).click();
};

export const closeSettings = async (page: Page) => {
  await page.getByRole('button', { name: '完成', exact: true }).click();
};

export const saveScript = async (page: Page) => {
  const url = page.url();
  await page.getByRole('button', { name: '保存', exact: true }).click();
  const toast = page
    .getByRole('region', { name: '通知' })
    .locator('.alert')
    .filter({ hasText: '脚本已保存。' });
  await expect(toast).toBeVisible();
  await toast.getByRole('button', { name: '关闭' }).click();
  await expect(toast).toBeHidden();
  await expect(page.getByText('未保存', { exact: true })).toBeHidden();
  await expect(page).toHaveURL(url);
};

export const saveSchedule = async (page: Page, enabled: boolean) => {
  await openSettings(page);
  const schedule = page.getByRole('switch', { name: '定时运行', exact: true });
  await expect(schedule).toBeChecked({ checked: !enabled });
  await schedule.click();
  await closeSettings(page);
  await saveScript(page);
};

export const enterCode = async (page: Page, code: string) => {
  await page.getByRole('tab', { name: '编辑', exact: true }).click();
  const editor = page.getByRole('textbox', { name: 'Lua 脚本', exact: true });
  await editor.press('ControlOrMeta+a');
  await page.keyboard.insertText(code);
};

export const runDraft = async (page: Page, code: string) => {
  await enterCode(page, code);
  await page.getByRole('button', { name: '试运行', exact: true }).click();
};
