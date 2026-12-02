import { randomUUID } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { fixtureURL } from './env';

const llmCode = `local text = assert(ctx.llm('Summarize', {system = 'Be brief'}))
local data = assert(ctx.llm('Classify', {json = true}))
ctx.log(text, data.label)
return {title = 'LLM', link = '${fixtureURL}', description = '', items = {}}`;

test('Configure the LLM and trial-run a script that calls it', async ({
  page,
}) => {
  await page.goto('/settings');
  await page
    .getByRole('textbox', { name: '接口地址' })
    .fill(`${fixtureURL}/llm`);
  await page.getByLabel('API 密钥', { exact: true }).fill('e2e-key');
  await page.getByRole('textbox', { name: '默认模型' }).fill('fixture-model');
  await page.getByRole('button', { name: '保存设置' }).click();
  await expect(page.getByText('设置已保存。')).toBeVisible();
  await expect(page.getByLabel('API 密钥', { exact: true })).toHaveValue('');
  await expect(page.getByText('已设置（••••）；留空保持不变。')).toBeVisible();

  await page.goto('/scripts/new');
  await page
    .getByRole('textbox', { name: '脚本名称' })
    .fill(`LLM ${randomUUID()}`);
  await page
    .getByRole('textbox', { name: 'Lua 脚本' })
    .press('ControlOrMeta+a');
  await page.keyboard.insertText(llmCode);
  await page.getByRole('button', { name: '试运行', exact: true }).click();
  await expect(page.getByRole('heading', { name: '试运行结果' })).toBeVisible();
  await expect(
    page.getByText('fixture reply positive', { exact: true })
  ).toBeVisible();

  await page.goto('/');
  const usage = page.getByText('今日 LLM token').locator('..');
  await expect(usage).toContainText('30 / 不限');
});
