import { randomUUID } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { fixtureURL } from './env';
import { enterCode, openNewScript } from './records';

const fullTextCode = `local page = assert(ctx.fetch('${fixtureURL}/article.html'))
local article = assert(ctx.extract(page.body, page.url))
local html = page.body
local heading = ctx.html.select(html, "h1", "textContent")[1]
local _, browser_err = ctx.browserless.unblock(page.url)
ctx.log(page.status, heading)
ctx.log(browser_err)
return {
  title = '全文', link = page.url, description = '',
  items = {{guid = 'article', title = article.title, link = page.url,
    description = article.content, pubDate = 0}},
}`;

const selectLinksCode = `local page = assert(ctx.fetch('${fixtureURL}/links.html'))
local links = assert(ctx.html.select(page.body, 'ul.links > li > a[href]', 'href'))
local items = {}
for _, link in ipairs(links) do
  items[#items + 1] = {
    guid = link, title = link, link = page.url, description = '', pubDate = 0,
  }
end
return {title = '链接', link = page.url, description = '', items = items}`;

test('Trial-run a script that fetches and extracts a page', async ({
  page,
}) => {
  await openNewScript(page, `全文 ${randomUUID()}`);
  await enterCode(page, fullTextCode);
  await page.getByRole('button', { name: '试运行', exact: true }).click();

  await expect(page.getByRole('heading', { name: '试运行结果' })).toBeVisible();
  const title = page.getByRole('heading', { name: '月の記事', level: 4 });
  await expect(title).toBeVisible();
  await expect(page.getByRole('listitem').filter({ has: title })).toContainText(
    'fishermen return'
  );
  await expect(
    page.getByText('200 月の記事\nbrowserless not configured', { exact: true })
  ).toBeVisible();
});

test('Trial-run a script that selects links from a page', async ({ page }) => {
  await openNewScript(page, `链接 ${randomUUID()}`);
  await enterCode(page, selectLinksCode);
  await page.getByRole('button', { name: '试运行', exact: true }).click();

  await expect(page.getByRole('heading', { name: '试运行结果' })).toBeVisible();
  await expect(page.getByRole('heading', { level: 4 })).toHaveText([
    '/rss.xml',
    '/atom.xml',
  ]);
});
