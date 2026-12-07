import { randomUUID } from 'node:crypto';
import { expect, type Page, test } from '@playwright/test';
import { appURL, fixtureURL } from './env';
import { createFeed } from './records';

const trialCode = `local items = {}
for _, feed in ipairs(ctx.feeds()) do
  ctx.log(feed.title, #feed.items)
  for _, item in ipairs(feed.items) do
    items[#items + 1] = {
      guid = item.id, title = item.title, link = item.link,
      description = item.description, pubDate = item.pub_date,
    }
  end
end
return {title = '合并订阅源', link = '${fixtureURL}', description = '', items = items}`;

const invalidReturn = `
return {
  title = '无效输出', link = '${fixtureURL}', description = '',
  items = {{guid = 'item-1', title = '无效条目', link = '${fixtureURL}',
    description = '', pubDate = 'yesterday'}},
}`;

const openNewScript = async (page: Page, name: string) => {
  await page.goto('/');
  await page.getByRole('link', { name: '新建脚本' }).click();
  await page.getByRole('textbox', { name: '脚本名称' }).fill(name);
};

const enterCode = async (page: Page, code: string) => {
  const editor = page.getByRole('textbox', { name: 'Lua 脚本' });
  await editor.press('ControlOrMeta+a');
  await page.keyboard.insertText(code);
};

test('Trial-run a draft', async ({ page, request }) => {
  const rss = `新闻 ${randomUUID()}`;
  const atom = `期刊 ${randomUUID()}`;
  await createFeed(request, rss, 'rss.xml');
  await createFeed(request, atom, 'atom.xml');

  const name = `合并订阅源 ${randomUUID()}`;
  await openNewScript(page, name);
  await page.getByRole('checkbox', { name: rss, exact: true }).check();
  await page.getByRole('checkbox', { name: atom, exact: true }).check();
  await enterCode(page, trialCode);
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await expect(page).toHaveURL(/\/scripts\/[\da-f-]{36}$/);
  await expect(page.getByRole('heading', { name, exact: true })).toBeVisible();
  await expect(
    page.getByRole('checkbox', { name: rss, exact: true })
  ).toBeChecked();
  await expect(
    page.getByRole('checkbox', { name: atom, exact: true })
  ).toBeChecked();

  const draft = trialCode.replace(
    'ctx.log(feed.title',
    'ctx.log("草稿", feed.title'
  );
  await enterCode(page, draft);
  await page.getByRole('button', { name: '试运行', exact: true }).click();
  await expect(page.getByRole('heading', { name: '试运行结果' })).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'RSS 新闻条目' })
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Atom 期刊条目' })
  ).toBeVisible();
  await expect(page.getByRole('heading', { name: '试运行日志' })).toBeVisible();
  await expect(
    page.getByText('草稿 新闻 RSS 1\n草稿 期刊 Atom 1', { exact: true })
  ).toBeVisible();
});

test('Pause and resume a saved script', async ({ page }) => {
  const name = `暂停与恢复 ${randomUUID()}`;
  await openNewScript(page, name);
  await enterCode(page, trialCode);
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await expect(page).toHaveURL(/\/scripts\/[\da-f-]{36}$/);
  await expect(page.getByRole('heading', { name, exact: true })).toBeVisible();

  const pause = page.getByRole('button', { name: '暂停脚本', exact: true });
  const resume = page.getByRole('button', { name: '恢复脚本', exact: true });
  const paused = page.getByText('已暂停', { exact: true });

  await pause.click();
  await expect(paused).toBeVisible();
  await page.reload();
  await expect(resume).toBeVisible();
  await expect(paused).toBeVisible();

  await resume.click();
  await expect(pause).toBeVisible();
  await expect(paused).toHaveCount(0);
  await page.reload();
  await expect(pause).toBeVisible();
  await expect(paused).toHaveCount(0);
});

test('An invalid return value fails the whole run', async ({ page }) => {
  await openNewScript(page, `字段错误 ${randomUUID()}`);
  await enterCode(page, invalidReturn);
  await page.getByRole('button', { name: '试运行', exact: true }).click();
  await expect(page.getByRole('heading', { name: '试运行结果' })).toBeVisible();
  await expect(page.getByRole('alert')).toContainText('items[1].pubDate');
});

test('A trial reaches its deadline and the next trial succeeds', async ({
  page,
}) => {
  test.setTimeout(90_000);
  await openNewScript(page, `运行超时 ${randomUUID()}`);
  await page
    .getByRole('group', { name: '运行超时', exact: true })
    .getByRole('checkbox', { name: /使用全局设置/ })
    .uncheck();
  await page.getByRole('spinbutton', { name: '运行超时' }).fill('30');
  await enterCode(page, 'while true do end');
  const trial = page.getByRole('button', { name: '试运行', exact: true });
  await trial.click();
  await expect(page.getByRole('alert')).toHaveText(/^run deadline exceeded\b/, {
    timeout: 60_000,
  });

  await enterCode(page, trialCode);
  await trial.click();
  await expect(page.getByText('没有条目', { exact: true })).toBeVisible();
});

test('A trial exceeds its memory limit and the next trial succeeds', async ({
  page,
}) => {
  await openNewScript(page, `内存上限 ${randomUUID()}`);
  await page
    .getByRole('group', { name: '内存上限', exact: true })
    .getByRole('checkbox', { name: /使用全局设置/ })
    .uncheck();
  await page.getByRole('spinbutton', { name: '内存上限' }).fill('16');
  await enterCode(page, 'local s = "x" while true do s = s .. s end');
  const trial = page.getByRole('button', { name: '试运行', exact: true });
  await trial.click();
  await expect(page.getByRole('alert')).toHaveText('memory limit exceeded');

  await enterCode(page, trialCode);
  await trial.click();
  await expect(page.getByText('没有条目', { exact: true })).toBeVisible();
});

test('Syntax check', async ({ page }) => {
  await openNewScript(page, `语法错误 ${randomUUID()}`);
  await enterCode(page, 'local value = 1\nreturn )');
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await expect(page.getByRole('alert')).toContainText('script:2:');
  await expect(page).toHaveURL('/scripts/new');
});

test('Output before any success', async ({ page, context }) => {
  const name = `没有成功输出 ${randomUUID()}`;
  await openNewScript(page, name);
  await enterCode(page, 'error("始终失败")');
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await expect(page).toHaveURL(/\/scripts\/[\da-f-]{36}$/);
  await expect(page.getByRole('heading', { name, exact: true })).toBeVisible();
  await page.getByRole('button', { name: '试运行', exact: true }).click();
  await expect(page.getByRole('alert')).toContainText('始终失败');

  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.getByRole('button', { name: `复制 ${name} 的输出网址` }).click();
  await expect(page.getByText('已复制到剪贴板。')).toBeVisible();
  const outputURL = new URL(
    await page.evaluate(() => navigator.clipboard.readText())
  );
  const scriptID = new URL(page.url()).pathname.slice('/scripts/'.length);
  expect(outputURL.origin).toBe(appURL);
  expect(outputURL.pathname).toBe(`/rss/${scriptID}.xml`);
  const response = await fetch(outputURL, { redirect: 'manual' });
  expect(response.status).toBe(404);
});
