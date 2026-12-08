import { randomUUID } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { fixtureURL } from './env';
import { enterCode, openNewScript } from './records';

const llmCode = `local text = assert(ctx.llm('Summarize', {system = 'Be brief'}))
local data = assert(ctx.llm('Classify', {json = true}))
ctx.log(text, data.label)
return {title = 'LLM', link = '${fixtureURL}', description = '', items = {}}`;

test('Configure the LLM and trial-run a script that calls it', async ({
  page,
}) => {
  await page.goto('/settings');
  await page.getByRole('tab', { name: 'LLM', exact: true }).click();
  await page
    .getByRole('textbox', { name: '接口地址' })
    .fill(`${fixtureURL}/llm`);
  await page.getByLabel('API 密钥', { exact: true }).fill('e2e-key');
  await page.getByRole('textbox', { name: '默认模型' }).fill('fixture-model');
  await page.getByRole('button', { name: '保存设置' }).click();
  await expect(page.getByText('设置已保存。')).toBeVisible();
  await expect(page.getByLabel('API 密钥', { exact: true })).toHaveValue('');
  await expect(page.getByLabel('API 密钥', { exact: true })).toHaveAttribute(
    'placeholder',
    '留空则保持已保存的 API 密钥'
  );

  await openNewScript(page, `LLM ${randomUUID()}`);
  await enterCode(page, llmCode);
  await page.getByRole('button', { name: '试运行', exact: true }).click();
  await expect(page.getByRole('heading', { name: '试运行结果' })).toBeVisible();
  await expect(
    page.getByText('fixture reply positive', { exact: true })
  ).toBeVisible();

  await page.goto('/');
  const usage = page.getByText('今日 LLM token', { exact: true }).locator('..');
  await expect(usage.getByText('30 / 不限', { exact: true })).toBeVisible();
});
