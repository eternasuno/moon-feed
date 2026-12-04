import { randomUUID } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { fixtureURL } from './env';

const fullTextCode = `local page = assert(ctx.fetch('${fixtureURL}/article.html'))
local article = assert(ctx.extract(page.body, page.url))
local heading = ctx.html.xpath(page.body, 'string(//h1)')[1]
local _, browser_err = ctx.fetch(page.url, {browser = true})
ctx.log(page.status, heading)
ctx.log(browser_err)
return {
  title = '全文', link = page.url, description = '',
  items = {{guid = 'article', title = article.title, link = page.url,
    description = article.content, pubDate = 0}},
}`;

test('Trial-run a script that fetches and extracts a page', async ({
  page,
}) => {
  await page.goto('/');
  await page.getByRole('link', { name: '新建脚本' }).click();
  await page
    .getByRole('textbox', { name: '脚本名称' })
    .fill(`全文 ${randomUUID()}`);
  await page
    .getByRole('textbox', { name: 'Lua 脚本' })
    .press('ControlOrMeta+a');
  await page.keyboard.insertText(fullTextCode);
  await page.getByRole('button', { name: '试运行', exact: true }).click();

  await expect(page.getByRole('heading', { name: '试运行结果' })).toBeVisible();
  await expect(
    page.getByRole('heading', { name: '月の記事', level: 4 })
  ).toBeVisible();
  await expect(page.getByText('fishermen return').first()).toBeVisible();
  await expect(
    page.getByText('200 月の記事\nbrowserless not configured', { exact: true })
  ).toBeVisible();
});
