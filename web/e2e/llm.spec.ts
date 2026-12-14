import { randomUUID } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { formatTokens } from '../src/format';
import { fixtureURL } from './env';
import { openNewScript, runDraft } from './records';

const hasDailyUsage = (
  stats: unknown
): stats is { llm: { tokens_today: number } } =>
  typeof stats === 'object' &&
  stats !== null &&
  'llm' in stats &&
  typeof stats.llm === 'object' &&
  stats.llm !== null &&
  'tokens_today' in stats.llm &&
  typeof stats.llm.tokens_today === 'number';

const llmCode = `local text = assert(ctx.llm.generate('Summarize', {system = 'Be brief'}))
local data = assert(ctx.llm.generate('Classify', {json = true}))
ctx.log(text, data.label)
return {title = 'LLM', link = '${fixtureURL}', description = '', items = {}}`;

test('Configure the LLM and trial-run a script that calls it', async ({
  page,
  request,
}) => {
  await page.goto('/settings');
  await page.getByRole('tab', { name: 'LLM', exact: true }).click();
  await page
    .getByRole('textbox', { name: '接口地址' })
    .fill(`${fixtureURL}/llm`);
  const panel = page.getByRole('tabpanel', { name: 'LLM' });
  await panel.getByLabel('API 密钥', { exact: true }).fill('e2e-key');
  await page.getByRole('textbox', { name: '默认模型' }).fill('fixture-model');
  await page.getByRole('button', { name: '保存设置' }).click();
  await expect(page.getByText('设置已保存。')).toBeVisible();

  await openNewScript(page, `LLM ${randomUUID()}`);
  const statsResponse = await request.get('/api/stats');
  await expect(statsResponse).toBeOK();
  const stats: unknown = await statsResponse.json();

  if (!hasDailyUsage(stats)) {
    throw new Error('Expected /api/stats to include daily LLM token usage');
  }

  const expectedTotal = formatTokens(stats.llm.tokens_today + 3000, 'zh-CN');
  await runDraft(page, llmCode);
  await expect(page.getByRole('heading', { name: '试运行结果' })).toBeVisible();
  await expect(
    page.getByText('fixture reply positive', { exact: true })
  ).toBeVisible();

  await page.goto('/');
  const usage = page.getByText('今日 LLM token', { exact: true }).locator('..');
  await expect(
    usage.getByText(`${expectedTotal} / 不限`, { exact: true })
  ).toBeVisible();
});

const decisionCode = `local answers = assert(ctx.llm.decide('Sponsored laptop review', {
  ad = {type = 'noul', instructions = 'Is this an ad?'},
  topic = {type = 'choice', instructions = 'Select a topic',
    criteria = {tech = 'Technology', other = 'Other'}}
}))
ctx.log('ad', answers.ad.noul, 'topic', answers.topic.choice, answers.topic.confidence)
return {title = 'Decision', link = '${fixtureURL}', description = '', items = {}}`;

test('Configure Decision and trial-run noul and choice questions', async ({
  page,
}) => {
  await page.goto('/settings');
  await page.getByRole('tab', { name: '决策模型' }).click();
  const panel = page.getByRole('tabpanel', { name: '决策模型' });
  await panel
    .getByRole('textbox', { name: '接口地址' })
    .fill(`${fixtureURL}/decide`);
  await panel.getByLabel('API 密钥', { exact: true }).fill('e2e-decision-key');
  await panel.getByRole('textbox', { name: '模型' }).fill('fixture-decider');
  await page.getByRole('button', { name: '保存设置' }).click();
  await expect(page.getByText('设置已保存。')).toBeVisible();

  await openNewScript(page, `Decision ${randomUUID()}`);
  await runDraft(page, decisionCode);
  await expect(page.getByRole('heading', { name: '试运行结果' })).toBeVisible();
  await expect(
    page.getByText('ad 0.9 topic tech 0.8', { exact: true })
  ).toBeVisible();
});
