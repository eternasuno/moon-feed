import { randomUUID } from 'node:crypto';
import { expect, type Page, test } from '@playwright/test';
import { appURL, fixtureURL } from './env';
import { createSubscription } from './records';

const openSubscriptionEditor = async (
  page: Page,
  name: string,
  url: string
) => {
  await page.goto('/');
  await page.getByRole('link', { name: '订阅', exact: true }).click();
  await page.getByRole('button', { name: '添加订阅' }).click();
  const editor = page.getByRole('dialog', { name: '添加订阅' });
  await editor.getByRole('textbox', { name: '名称（可选）' }).fill(name);
  await editor.getByRole('textbox', { name: '订阅网址' }).fill(url);

  return editor;
};

test('Add a subscription', async ({ page }) => {
  const name = `新闻订阅 ${randomUUID()}`;
  const url = `${fixtureURL}/rss.xml`;
  const editor = await openSubscriptionEditor(page, name, url);
  const useGlobal = editor.getByRole('checkbox', { name: /^使用全局设置/ });
  await expect(useGlobal).toBeChecked();
  await useGlobal.uncheck();
  await editor.getByRole('spinbutton', { name: '最多条目数' }).fill('5');
  await editor.getByRole('button', { name: '保存订阅' }).click();
  await expect(editor).toBeHidden();

  await page.reload();
  const heading = page.getByRole('heading', { name, exact: true });
  const subscription = page.getByRole('listitem').filter({ has: heading });
  await expect(heading).toBeVisible();
  await expect(subscription.getByText(url, { exact: true })).toBeVisible();
  await expect(subscription.getByText('5 条', { exact: true })).toBeVisible();
});

test('Add a subscription — unreachable URL', async ({ page }) => {
  const name = `不可用订阅 ${randomUUID()}`;
  const url = `${fixtureURL}/unavailable.xml`;
  const editor = await openSubscriptionEditor(page, name, url);
  await editor.getByRole('button', { name: '保存订阅' }).click();

  const error = editor.getByRole('alert');
  await expect(error).toBeVisible();
  await expect(error).toHaveText('请检查输入。 upstream returned HTTP 503');
  await expect(
    editor.getByRole('textbox', { name: '订阅网址' })
  ).toHaveAttribute('aria-invalid', 'true');
  await expect(editor.getByRole('textbox', { name: '订阅网址' })).toHaveValue(
    url
  );
  await editor.getByRole('button', { name: '取消' }).click();
  await page.reload();
  const list = page.getByRole('list', { name: '订阅', exact: true });
  const empty = page.getByRole('heading', { name: '还没有订阅' });
  await expect(list.or(empty)).toBeVisible();
  await expect(page.getByRole('heading', { name, exact: true })).toHaveCount(0);
});

test('Delete a subscription selected by scripts', async ({ page, request }) => {
  const name = `待删除订阅 ${randomUUID()}`;
  const subscriptionID = await createSubscription(request, name, 'rss.xml');
  const scripts = [`新闻整理 ${randomUUID()}`, `新闻日报 ${randomUUID()}`];
  for (const script of scripts) {
    const response = await request.post('/api/scripts', {
      headers: { Origin: appURL },
      data: {
        name: script,
        code: 'return {}',
        subscription_ids: [subscriptionID],
      },
    });
    await expect(response).toBeOK();
  }

  await page.goto('/subscriptions');
  const title = `删除「${name}」`;
  await page.getByRole('button', { name: title }).click();
  const dialog = page.getByRole('dialog', { name: title });
  const listedScripts = dialog.getByRole('listitem');
  await expect(listedScripts).toHaveCount(scripts.length);
  for (const script of scripts) {
    await expect(listedScripts.filter({ hasText: script })).toBeVisible();
  }

  await expect(dialog).toContainText(
    '使用此订阅的脚本只有在下次成功运行后才会更新输出。'
  );
  await dialog.getByRole('button', { name: '删除', exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole('heading', { name, exact: true })).toHaveCount(0);
});
