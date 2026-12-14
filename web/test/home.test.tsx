import { screen, waitFor, within } from '@testing-library/dom';
import { flush } from 'solid-js';
import { expect, test, vi } from 'vitest';
import { list, stats } from '../src/api/scripts';
import { deferred, makeRun, makeScript, makeStats, now } from './fixtures';
import { renderApp } from './render';

const failed = makeScript({
  id: 'broken',
  name: 'Broken script',
  next_run_at: Date.now() + 3_600_000,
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
  for (const [label, value, detail] of [
    ['Total scripts', '3', '2 active · 1 paused'],
    ['Failed last run', '1', '2 succeeded last run'],
    ['Feeds', '2', ''],
    ['Running now', '1', ''],
  ] as const) {
    const stat = statsPanel.getByText(label).parentElement;
    expect(stat).toHaveTextContent(`${label}${value}${detail}`);
  }
};

const expectFailedRow = (row: HTMLElement) => {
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
};

test('shows run counts and filters failed and paused scripts', async () => {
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
  const scripts = within(screen.getByRole('region', { name: 'Scripts' }));
  const filters = within(
    scripts.getByRole('group', { name: 'Filter scripts' })
  );
  const all = filters.getByRole('button', { name: 'All 3' });
  const failedFilter = filters.getByRole('button', { name: 'Failed 1' });
  expect(all).toHaveAttribute('aria-pressed', 'true');
  const names = [makeScript().name, failed.name, running.name];
  expect(
    scripts.getAllByRole('listitem').map((row, index) => {
      return within(row).getByRole('link', { name: names[index] }).textContent;
    })
  ).toEqual(names);

  await user.click(failedFilter);
  flush();
  expect(failedFilter).toHaveAttribute('aria-pressed', 'true');
  expectFailedRow(scripts.getByRole('listitem'));

  await user.click(filters.getByRole('button', { name: 'Paused 1' }));
  flush();
  expect(
    within(scripts.getByRole('listitem')).getByRole('link', {
      name: running.name,
    })
  ).toHaveTextContent(running.name);

  await user.click(all);
  flush();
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

test('links to a new script with an encoded duplicate source ID', async () => {
  const script = makeScript({ id: 'source/id + copy?' });
  vi.mocked(list).mockResolvedValue([script]);
  renderApp('/');

  const duplicate = await screen.findByRole('link', {
    name: `Duplicate ${script.name}`,
  });
  expect(duplicate).toHaveAttribute(
    'href',
    `/scripts/new?from=${encodeURIComponent(script.id)}`
  );
});

test.each([
  [{ tokens_today: 1234, daily_limit: 5000 }, '1.2K / 5K'],
  [{ tokens_today: 0, daily_limit: 0 }, '0K / unlimited'],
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
    next_run_at: Date.now() + 3_600_000,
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

test('aborts a loading Home request on navigation and discards its late response', async () => {
  const pending = deferred<Array<ReturnType<typeof makeScript>>>();
  vi.mocked(list).mockReturnValue(pending.promise);
  const { user } = renderApp('/');
  expect(await screen.findByText('Loading…')).toBeVisible();
  await waitFor(() => expect(list).toHaveBeenCalledTimes(1));
  const signal = vi.mocked(list).mock.calls[0]?.[0];
  expect(signal?.aborted).toBe(false);

  await user.click(screen.getByRole('link', { name: 'Feeds' }));
  expect(await screen.findByText('No feeds yet')).toBeVisible();
  expect(signal?.aborted).toBe(true);

  pending.resolve([failed]);
  await pending.promise;
  flush();
  expect(screen.getByText('No feeds yet')).toBeVisible();
  expect(
    screen.queryByRole('link', { name: failed.name })
  ).not.toBeInTheDocument();
});
