import { randomUUID } from 'node:crypto';
import { expect, type Page, test } from '@playwright/test';
import { appURL, fixtureURL } from './env';
import {
  createFeed,
  enterCode,
  openNewScript,
  openSettings,
  runDraft,
  saveSchedule,
  saveScript,
} from './records';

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

const expectNextTrialToSucceed = async (page: Page) => {
  await runDraft(page, trialCode);
  await expect(page.getByText('没有条目', { exact: true })).toBeVisible();
  await expect(page.getByRole('alert')).toHaveCount(0);
};

const expectMergedDraft = async (page: Page) => {
  const draft = trialCode.replace(
    'ctx.log(feed.title',
    'ctx.log("草稿", feed.title'
  );
  await runDraft(page, draft);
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
};

test('Trial-run a draft', async ({ page, request }) => {
  const rss = `新闻 ${randomUUID()}`;
  const atom = `期刊 ${randomUUID()}`;
  await createFeed(request, rss, 'rss.xml');
  await createFeed(request, atom, 'atom.xml');

  const name = `合并订阅源 ${randomUUID()}`;
  await openNewScript(page, name);
  const picker = page.getByRole('button', { name: /^订阅源/ });
  await picker.click();
  await page.getByRole('checkbox', { name: rss, exact: true }).check();
  await page.getByRole('checkbox', { name: atom, exact: true }).check();
  await picker.click();
  await enterCode(page, trialCode);
  await saveScript(page);
  await page.reload();
  await expect(page.getByRole('textbox', { name: '脚本名称' })).toHaveValue(
    name
  );
  await picker.click();
  await expect(
    page.getByRole('checkbox', { name: rss, exact: true })
  ).toBeChecked();
  await expect(
    page.getByRole('checkbox', { name: atom, exact: true })
  ).toBeChecked();
  await picker.click();

  await test.step('Show both feeds and the draft log', () =>
    expectMergedDraft(page));

  await test.step('An invalid return value fails the whole run', async () => {
    await runDraft(page, invalidReturn);
    await expect(page.getByRole('alert')).toContainText('items[1].pubDate');
    await expect(
      page.getByRole('heading', { name: '无效条目', level: 4 })
    ).toHaveCount(0);
    await expect(
      page.getByRole('heading', { name: 'RSS 新闻条目' })
    ).toHaveCount(0);
    await expect(
      page.getByRole('heading', { name: 'Atom 期刊条目' })
    ).toHaveCount(0);
  });
});

test('Pausing an idle script stops scheduled runs', async ({ page }) => {
  await openNewScript(page, `暂停与恢复 ${randomUUID()}`);
  await enterCode(page, trialCode);
  await saveSchedule(page, true);
  const paused = page.getByText('已暂停', { exact: true });
  for (const enabled of [false, true]) {
    await saveSchedule(page, enabled);
    await page.reload();
    await expect(page.getByRole('textbox', { name: '脚本名称' })).toBeVisible();
    await expect(paused).toHaveCount(enabled ? 0 : 1);
    await expect(
      page.getByRole('switch', { name: '定时运行', exact: true })
    ).toBeChecked({ checked: enabled });
  }
});

test('A trial reaches its deadline and the next trial succeeds', async ({
  page,
}) => {
  test.setTimeout(90_000);
  await openNewScript(page, `运行超时 ${randomUUID()}`);
  await openSettings(page);
  await page.getByRole('switch', { name: '运行超时使用全局默认' }).click();
  await page.getByRole('spinbutton', { name: '运行超时' }).fill('30');
  await runDraft(page, 'while true do end');
  await expect(page.getByRole('alert')).toHaveText(/^run deadline exceeded\b/, {
    timeout: 60_000,
  });

  await expectNextTrialToSucceed(page);
});

test('A trial exceeds its memory limit and the next trial succeeds', async ({
  page,
}) => {
  await openNewScript(page, `内存上限 ${randomUUID()}`);
  await openSettings(page);
  await page.getByRole('switch', { name: '内存上限使用全局默认' }).click();
  await page.getByRole('spinbutton', { name: '内存上限' }).fill('16');
  await runDraft(page, 'local s = "x" while true do s = s .. s end');
  await expect(page.getByRole('alert')).toHaveText('memory limit exceeded');

  await expectNextTrialToSucceed(page);
});

test('Syntax check', async ({ page }) => {
  await openNewScript(page, `语法错误 ${randomUUID()}`);
  const url = page.url();
  const code = 'local value = 1\nreturn )';
  await enterCode(page, code);
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await expect(page.getByRole('alert')).toContainText('script:2:');
  await expect(page).toHaveURL(url);
  await expect(page.getByText('未保存', { exact: true })).toBeVisible();
  await expect(page.getByRole('textbox', { name: 'Lua 脚本' })).toHaveText(
    code,
    { useInnerText: true }
  );
});

test('Unsaved changes survive Stay and reload until Leave', async ({
  page,
}) => {
  await openNewScript(page, `草稿 ${randomUUID()}`);
  const url = page.url();
  const code = `return '${randomUUID()}'`;
  const editor = page.getByRole('textbox', { name: 'Lua 脚本' });
  const dialog = page.getByRole('dialog', { name: '离开而不保存？' });
  await enterCode(page, code);
  await page.goBack();
  await dialog.getByRole('button', { name: '留下' }).click();
  await expect(dialog).toBeHidden();
  await expect(page).toHaveURL(url);
  await expect(editor).toHaveText(code);

  const preferences = page.getByRole('button', { name: '偏好设置' });
  await preferences.click();
  await page.getByRole('button', { name: '退出登录' }).click();
  await dialog.getByRole('button', { name: '留下' }).click();
  await expect(dialog).toBeHidden();
  await expect(preferences).toBeFocused();
  await expect(page).toHaveURL(url);

  const prompts: Array<string> = [];
  page.on('dialog', async (prompt) => {
    prompts.push(prompt.type());
    await prompt.accept();
  });
  await page.reload();
  expect(prompts).toEqual(['beforeunload']);
  await expect(editor).toHaveText(code);
  await expect(page.getByText('未保存', { exact: true })).toBeVisible();
  await page.goBack();
  await dialog.getByRole('button', { name: '离开', exact: true }).click();
  await expect(page).toHaveURL('/');
});

test('Output before any success', async ({ page, context }) => {
  const name = `没有成功输出 ${randomUUID()}`;
  await openNewScript(page, name);
  await enterCode(page, 'error("始终失败")');
  await saveScript(page);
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
