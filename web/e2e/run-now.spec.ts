import { randomUUID } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { createScript, openNewScript, saveSchedule } from './records';

test('A paused script cannot be run now', async ({ page, request }) => {
  const name = `暂停脚本 ${randomUUID()}`;
  await createScript(request, { name, code: 'return {}', status: 'paused' });
  await page.goto('/');
  const run = page.getByRole('button', {
    name: `立即运行 ${name}`,
    exact: true,
  });
  await expect(run).toBeDisabled();

  // Exercise browser hit testing where the disabled button overlaps the row link.
  await run.click({ force: true });
  await expect(page).toHaveURL('/');
});

test('First run right after creation', async ({ page }) => {
  const name = `新脚本 ${randomUUID()}`;
  await openNewScript(page, name);
  await saveSchedule(page, true);
  await page.getByRole('link', { name: '返回首页' }).click();
  const row = page.getByRole('listitem').filter({
    has: page.getByRole('link', { name, exact: true }),
  });
  await expect(row.getByText('排队中', { exact: true })).toBeVisible();
  const run = row.getByRole('button', {
    name: `立即运行 ${name}`,
    exact: true,
  });
  await expect(run).toBeDisabled();
  await expect(run).toHaveAccessibleDescription('已在排队中');
});
