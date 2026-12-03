import { screen, within } from '@testing-library/dom';
import { flush } from 'solid-js';
import { expect, test, vi } from 'vitest';
import { list, stats } from '../src/api/scripts';
import { makeRun, makeScript, makeStats, now } from './fixtures';
import { renderApp } from './render';

const failed = makeScript({
  id: 'broken',
  name: 'Broken script',
  last_run: makeRun({
    status: 'failed',
    error: 'upstream timeout',
    item_count: null,
  }),
  last_success_at: null,
  output_url: '/rss/broken.xml',
});

const running = makeScript({
  id: 'running',
  name: 'Live headlines',
  status: 'paused',
  state: 'running',
  started_at: now,
  next_run_at: null,
});

const expectCounts = (statsPanel: ReturnType<typeof within>) => {
  for (const [label, count] of [
    ['Total scripts', 3],
    ['Succeeded last run', 2],
    ['Paused scripts', 1],
    ['Feeds', 2],
    ['Running now', 1],
  ] as const) {
    expect(statsPanel.getByText(label).parentElement).toHaveTextContent(
      String(count)
    );
  }
};

test('shows run counts and toggles the failed script filter', async () => {
  vi.mocked(list).mockResolvedValue([makeScript(), failed, running]);
  vi.mocked(stats).mockResolvedValue({
    scripts: { total: 3, active: 2, paused: 1, succeeded: 2, failed: 1 },
    feeds: 2,
    running: 1,
    llm: { tokens_today: 0, daily_limit: 0 },
  });
  const { user } = renderApp('/');
  const statsPanel = within(
    await screen.findByRole('region', { name: 'Run statistics' })
  );
  expectCounts(statsPanel);
  const filter = statsPanel.getByRole('button', { name: 'Failed last run 1' });
  const scripts = within(screen.getByRole('list', { name: 'Scripts' }));
  expect(scripts.getAllByRole('listitem')).toHaveLength(3);

  await user.click(filter);
  flush();
  expect(filter).toHaveAttribute('aria-pressed', 'true');
  const row = scripts.getByRole('listitem');
  expect(row).toHaveTextContent('upstream timeout');
  expect(within(row).getByText('Failed')).toBeVisible();
  expect(within(row).getByText('Never')).toBeVisible();
  expect(row.querySelector('time')).toHaveAttribute(
    'datetime',
    new Date(now - 5000).toISOString()
  );
  expect(
    within(row).getByRole('link', { name: 'Broken script' })
  ).toHaveAttribute('href', '/scripts/broken');

  await user.click(filter);
  flush();
  expect(filter).toHaveAttribute('aria-pressed', 'false');
  expect(scripts.getAllByRole('listitem')).toHaveLength(3);
});

test('copies a script output URL and provides a new script link', async () => {
  const script = makeScript();
  vi.mocked(list).mockResolvedValue([script]);
  const { user } = renderApp('/');

  await user.click(
    await screen.findByRole('button', {
      name: `Copy output URL for ${script.name}`,
    })
  );
  expect(await screen.findByText('Copied to the clipboard.')).toBeVisible();
  expect(await navigator.clipboard.readText()).toBe(script.output_url);
  const newScript = screen.getByRole('link', { name: 'New script' });
  expect(newScript).toHaveAttribute('href', '/scripts/new');
  await user.click(newScript);
  expect(
    await screen.findByRole('heading', { name: 'New script' })
  ).toBeVisible();
});

test.each([
  [{ tokens_today: 1234, daily_limit: 5000 }, '1,234 / 5,000'],
  [{ tokens_today: 0, daily_limit: 0 }, '0 / unlimited'],
])('shows LLM token usage %o', async (llm, text) => {
  vi.mocked(stats).mockResolvedValue({ ...makeStats(), llm });
  renderApp('/');
  const label = await screen.findByText('LLM tokens today');

  expect(label.parentElement).toHaveTextContent(text);
});

test('shows both running and paused badges and falls back to never run', async () => {
  const never = makeScript({
    id: 'never',
    name: 'New headlines',
    last_run: null,
    last_success_at: null,
  });
  vi.mocked(list).mockResolvedValue([running, never]);
  renderApp('/');

  const runningLink = await screen.findByRole('link', { name: running.name });
  expect(runningLink.closest('li')).toHaveTextContent('Running');
  expect(runningLink.closest('li')).toHaveTextContent('Paused');
  expect(runningLink.closest('li')).not.toHaveTextContent('Succeeded');
  const neverLink = screen.getByRole('link', { name: never.name });
  expect(neverLink.closest('li')).toHaveTextContent('Never run');
});
