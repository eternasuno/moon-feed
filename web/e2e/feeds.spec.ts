import { randomUUID } from 'node:crypto';
import { expect, type Page, test } from '@playwright/test';
import { appURL, fixtureURL } from './env';
import { createFeed } from './records';

const openFeedEditor = async (page: Page, name: string, url: string) => {
  await page.goto('/');
  await page.getByRole('link', { name: '订阅源', exact: true }).click();
  await page.getByRole('button', { name: '添加订阅源' }).click();
  const editor = page.getByRole('dialog', { name: '添加订阅源' });
  await editor.getByRole('textbox', { name: '名称（可选）' }).fill(name);
  await editor.getByRole('textbox', { name: '订阅源网址' }).fill(url);

  return editor;
};

test('Add a feed', async ({ page }) => {
  const name = `新闻订阅源 ${randomUUID()}`;
  const url = `${fixtureURL}/rss.xml`;
  const editor = await openFeedEditor(page, name, url);
  const useGlobal = editor.getByRole('checkbox', { name: /^使用全局设置/ });
  await expect(useGlobal).toBeChecked();
  await useGlobal.uncheck();
  await editor.getByRole('spinbutton', { name: '最多条目数' }).fill('5');
  await editor.getByRole('button', { name: '保存订阅源' }).click();
  await expect(editor).toBeHidden();

  await page.reload();
  const heading = page.getByRole('heading', { name, exact: true });
  const feed = page.getByRole('listitem').filter({ has: heading });
  await expect(heading).toBeVisible();
  await expect(feed.getByText(url, { exact: true })).toBeVisible();
  await expect(feed.getByText('5 条', { exact: true })).toBeVisible();
});

test('Add a feed — unreachable URL', async ({ page }) => {
  const name = `不可用订阅源 ${randomUUID()}`;
  const url = `${fixtureURL}/unavailable.xml`;
  const editor = await openFeedEditor(page, name, url);
  await editor.getByRole('button', { name: '保存订阅源' }).click();

  const error = editor.getByRole('alert');
  await expect(error).toBeVisible();
  await expect(error).toHaveText('请检查输入。 upstream returned HTTP 503');
  const urlField = editor.getByRole('textbox', { name: '订阅源网址' });
  await expect(urlField).toHaveAttribute('aria-invalid', 'true');
  await expect(urlField).toHaveValue(url);
  await editor.getByRole('button', { name: '取消' }).click();
  await page.reload();
  const list = page.getByRole('list', { name: '全部订阅源', exact: true });
  const empty = page.getByText('还没有订阅源', { exact: true });
  await expect(list.or(empty)).toBeVisible();
  await expect(page.getByRole('heading', { name, exact: true })).toHaveCount(0);
  await expect(list.getByText(url, { exact: true })).toHaveCount(0);
});

test('Delete a feed selected by scripts', async ({ page, request }) => {
  const name = `待删除订阅源 ${randomUUID()}`;
  const feedID = await createFeed(request, name, 'rss.xml');
  const scripts = [`新闻整理 ${randomUUID()}`, `新闻日报 ${randomUUID()}`];
  for (const script of scripts) {
    const response = await request.post('/api/scripts', {
      headers: { Origin: appURL },
      data: {
        name: script,
        code: 'return {}',
        feed_ids: [feedID],
      },
    });
    await expect(response).toBeOK();
  }

  await page.goto('/feeds');
  await page
    .getByRole('button', { name: `删除「${name}」`, exact: true })
    .click();
  const dialog = page.getByRole('dialog', {
    name: `删除“${name}”？`,
    exact: true,
  });
  const listedScripts = dialog
    .getByRole('list', { name: '使用此订阅源的脚本', exact: true })
    .getByRole('listitem');
  await expect(listedScripts).toHaveCount(scripts.length);
  for (const script of scripts) {
    await expect(
      listedScripts.getByRole('link', { name: script, exact: true })
    ).toBeVisible();
  }

  await expect(dialog).toContainText(
    '使用此订阅源的脚本只有在下次成功运行后才会更新输出。'
  );
  await dialog.getByRole('button', { name: '删除', exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole('heading', { name, exact: true })).toHaveCount(0);
});
