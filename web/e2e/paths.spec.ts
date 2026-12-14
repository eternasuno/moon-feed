import { randomUUID } from 'node:crypto';
import { expect } from '@playwright/test';
import { appURL, fixtureURL } from './env';
import { createScript, test } from './records';

test('One listener serves outputs, the API and the UI', async ({
  page,
  reader,
  request,
}) => {
  // Scheduled publication is covered by the scenario tests; a protected,
  // never-published output proves /rss/ is routed on this listener.
  const id = await createScript(request, {
    name: `Path separation ${randomUUID()}`,
    code: `return {title = 'Path separation', link = '${fixtureURL}', description = '', items = {}}`,
    status: 'paused',
    auth_required: true,
  });
  expect((await reader.get('/api/session')).status()).toBe(401);
  const output = await reader.get(`/rss/${id}.xml`);
  expect(output.status()).toBe(401);
  expect(output.headers()['www-authenticate']).toContain('Basic');
  expect((await reader.get('/healthz')).status()).toBe(200);

  const home = await page.goto('/');
  expect(home?.status()).toBe(200);
  await expect(page).toHaveURL(`${appURL}/`);
  await expect(
    page.getByRole('link', { name: '设置', exact: true })
  ).toBeVisible();
});

test('Reserved prefixes are not served by the UI', async ({ request }) => {
  const rss = await request.get('/rss/unknown', { maxRedirects: 0 });
  expect(rss.status()).toBe(404);
  const api = await request.get('/api/unknown', { maxRedirects: 0 });
  expect(api.status()).toBe(404);
});
