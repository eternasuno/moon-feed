import { expect, test } from '@playwright/test';
import { password } from './env';

test.use({ storageState: { cookies: [], origins: [] } });

test('Sign in', async ({ page }) => {
  await page.goto('/');
  await expect(page).toHaveURL('/login');
  await expect(page.getByRole('heading', { name: '欢迎回来' })).toBeVisible();
  await page.getByLabel('密码', { exact: true }).fill(password);
  await page.getByRole('button', { name: '登录', exact: true }).click();
  await expect(page).toHaveURL('/');
  await expect(
    page.getByRole('button', { name: '新建脚本', exact: true })
  ).toBeVisible();
  await page.reload();
  await expect(page).toHaveURL('/');
  await page.getByRole('button', { name: '偏好设置' }).click();
  await expect(page.getByRole('button', { name: '退出登录' })).toBeVisible();
});
