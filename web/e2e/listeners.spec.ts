import { randomUUID } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { appURL, fixtureURL, rssURL } from './env';
import { createScript } from './records';

test('Admin and RSS listeners serve separate routes', async ({ request }) => {
  const id = await createScript(request, {
    name: `Listener separation ${randomUUID()}`,
    code: `return {title = 'Listener separation', link = '${fixtureURL}', description = '', items = {}}`,
    status: 'paused',
    auth_required: true,
  });
  const outputPath = `/rss/${id}.xml`;
  const status = async (url: string) =>
    (await request.get(url, { maxRedirects: 0 })).status();

  expect(await status(`${appURL}${outputPath}`)).toBe(404);
  expect(await status(`${rssURL}${outputPath}`)).toBe(401);
  expect(await status(`${rssURL}/api/session`)).toBe(404);
  expect(await status(`${rssURL}/`)).toBe(404);
  expect(await status(`${rssURL}/healthz`)).toBe(200);
});
