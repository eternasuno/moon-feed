import { screen, within } from '@testing-library/dom';
import { flush } from 'solid-js';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { list, runNow, stats } from '../src/api/scripts';
import { deferred, makeRun, makeScript, makeStats, now } from './fixtures';
import { renderApp } from './render';

const due = makeScript({ next_run_at: now - 1 });
const hour = 3_600_000;
const later = makeScript({
  id: 'later',
  name: 'Later',
  next_run_at: now + hour,
});

beforeEach(() => {
  vi.useFakeTimers({
    now,
    toFake: [
      'Date',
      'setTimeout',
      'clearTimeout',
      'setInterval',
      'clearInterval',
    ],
  });
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

const visibility = (state: DocumentVisibilityState) => {
  vi.spyOn(document, 'visibilityState', 'get').mockReturnValue(state);
  document.dispatchEvent(new Event('visibilitychange'));
};

const advance = async (ms = 0) => {
  await vi.advanceTimersByTimeAsync(ms);
  flush();
};

const expectRequests = (count: number) => {
  expect(list).toHaveBeenCalledTimes(count);
  expect(stats).toHaveBeenCalledTimes(count);
};

const home = async (rows = [due]) => {
  vi.mocked(list).mockResolvedValue(rows);
  renderApp('/');
  await advance();
  expect(screen.getByRole('link', { name: due.name })).toBeVisible();
  expectRequests(1);
};

const run = () =>
  screen.getByRole('button', { name: `Run ${later.name} now` }).click();

test.each([
  ['due', due],
  [
    'running',
    makeScript({ state: 'running', started_at: now, next_run_at: null }),
  ],
] as const)(
  'polls a %s script after 30 seconds and stops when idle until later',
  async (_, row) => {
    await home([row]);
    vi.mocked(list).mockResolvedValue([makeScript()]);
    await advance(29_999);
    expectRequests(1);
    await advance(1);
    expectRequests(2);
    await advance(60_000);
    expectRequests(2);
  }
);

test('refreshes at the earliest future due time', async () => {
  await home([
    makeScript(),
    makeScript({ id: 'soon', name: 'Soon', next_run_at: now + 47_000 }),
  ]);
  await advance(46_999);
  expectRequests(1);
  await advance(1);
  expectRequests(2);
});

test('wakes after one hour without requesting data until due', async () => {
  const timeout = vi.spyOn(window, 'setTimeout');
  await home([makeScript({ next_run_at: now + hour + 17_000 })]);
  expect(timeout).toHaveBeenCalledWith(expect.any(Function), hour);
  await advance(hour);
  expectRequests(1);
  expect(timeout).toHaveBeenCalledWith(expect.any(Function), 17_000);
  await advance(16_999);
  expectRequests(1);
  await advance(1);
  expectRequests(2);
});

const startRefresh = async () => {
  const rows = deferred<Array<typeof due>>();
  vi.mocked(list).mockReturnValueOnce(rows.promise);
  await advance(30_000);
  expectRequests(2);

  return rows;
};

test('coalesces run completions during a GET into one follow-up refresh', async () => {
  const other = makeScript({
    id: 'other',
    name: 'Other',
    next_run_at: now + hour,
  });
  await home([due, later, other]);
  const rows = await startRefresh();
  const post = deferred<void>();
  vi.mocked(runNow).mockReturnValue(post.promise);
  run();
  screen.getByRole('button', { name: 'Run Other now' }).click();
  expect(runNow).toHaveBeenCalledTimes(2);
  post.resolve();
  await advance();
  expectRequests(2);
  rows.resolve([due, later, other]);
  await advance();
  expectRequests(3);
});

test('keeps rows silently on list failure and retries 30 seconds after late stats settle', async () => {
  await home([makeScript({ next_run_at: now + hour })]);
  const counts = deferred<ReturnType<typeof makeStats>>();
  vi.mocked(stats).mockReturnValueOnce(counts.promise);
  vi.mocked(list).mockRejectedValueOnce(new Error('offline'));
  visibility('hidden');
  visibility('visible');
  await advance();
  expectRequests(2);
  expect(screen.getByText(due.name)).toBeVisible();
  expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  expect(
    screen.getByRole('region', { name: 'Notifications' })
  ).toBeEmptyDOMElement();
  await advance(45_000);
  expectRequests(2);
  counts.resolve({ ...makeStats(), feeds: 17 });
  await advance();
  const panel = within(screen.getByRole('region', { name: 'Run statistics' }));
  expect(panel.getByText('Feeds').parentElement).toHaveTextContent('Feeds17');
  expect(screen.getByText(due.name)).toBeVisible();
  expect(
    screen.getByRole('region', { name: 'Notifications' })
  ).toBeEmptyDOMElement();
  await advance(29_999);
  expectRequests(2);
  await advance(1);
  expectRequests(3);
});

test('applies fresh rows and retries in 30 seconds when only stats fail', async () => {
  await home();
  vi.mocked(stats).mockRejectedValueOnce(new Error('offline'));
  vi.mocked(list).mockResolvedValue([makeScript({ name: 'Updated' })]);
  await advance(30_000);
  expectRequests(2);
  expect(screen.getByRole('link', { name: 'Updated' })).toBeVisible();
  expect(
    screen.getByRole('region', { name: 'Notifications' })
  ).toBeEmptyDOMElement();
  await advance(29_999);
  expectRequests(2);
  await advance(1);
  expectRequests(3);
});

test('preserves the filter, row and focus without a loading fallback', async () => {
  const failed = makeScript({ last_run: makeRun({ status: 'failed' }) });
  const hidden = { ...due, id: 'hidden', name: 'Hidden' };
  await home([failed, hidden]);
  const filter = screen.getByRole('button', { name: 'Failed 1' });
  filter.click();
  flush();
  const link = screen.getByRole('link', { name: failed.name });
  const row = link.closest('li');
  link.focus();
  const rows = await startRefresh();
  expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  expect(link).toHaveFocus();
  rows.resolve([hidden, { ...failed, name: 'Renamed' }]);
  await advance();
  const renamed = screen.getByRole('link', { name: 'Renamed' });
  expect(renamed.closest('li')).toBe(row);
  expect(renamed).toHaveFocus();
  expect(filter).toHaveAttribute('aria-pressed', 'true');
  expect(screen.queryByText(hidden.name)).not.toBeInTheDocument();
  await advance(30_000);
  expectRequests(3);
  expect(screen.queryByText(hidden.name)).not.toBeInTheDocument();
});

test('suspends polling while hidden and refreshes once on return', async () => {
  await home();
  visibility('hidden');
  await advance(90_000);
  expectRequests(1);
  visibility('visible');
  await advance();
  expectRequests(2);
});

test('a refresh settling while hidden does not schedule another poll', async () => {
  await home();
  const rows = await startRefresh();
  visibility('hidden');
  const timeout = vi.spyOn(window, 'setTimeout');
  rows.resolve([due]);
  await advance();
  expect(timeout).not.toHaveBeenCalledWith(expect.any(Function), 30_000);
  await advance(60_000);
  expectRequests(2);
  visibility('visible');
  await advance();
  expectRequests(3);
});

test('defers a pending follow-up when the GET finishes while hidden', async () => {
  await home([due, later]);
  const rows = await startRefresh();
  vi.mocked(runNow).mockResolvedValue(undefined);
  run();
  await advance();
  expect(runNow).toHaveBeenCalledTimes(1);
  visibility('hidden');
  rows.resolve([due, later]);
  await advance(60_000);
  expectRequests(2);
  visibility('visible');
  await advance();
  expectRequests(3);
});

test('a POST finishing while hidden refreshes only once when visible', async () => {
  await home([due, later]);
  const post = deferred<void>();
  vi.mocked(runNow).mockReturnValue(post.promise);
  run();
  expect(runNow).toHaveBeenCalledTimes(1);
  visibility('hidden');
  post.resolve();
  await advance(60_000);
  expectRequests(1);
  visibility('visible');
  await advance();
  expectRequests(2);
});

test('retrying the initial list starts one poll per 30 seconds and one refresh per visibility restore', async () => {
  vi.mocked(list)
    .mockRejectedValueOnce(new ApiError('internal', 'List failed', 500))
    .mockResolvedValue([due]);
  renderApp('/');
  await advance();
  expectRequests(1);
  expect(screen.getByRole('alert')).toHaveTextContent(
    'A server error occurred.'
  );
  screen.getByRole('button', { name: 'Retry' }).click();
  await advance();
  expect(screen.getByRole('link', { name: due.name })).toBeVisible();
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  expect(list).toHaveBeenCalledTimes(2);
  vi.mocked(list).mockClear();
  vi.mocked(stats).mockClear();
  await advance(29_999);
  expectRequests(0);
  await advance(1);
  expectRequests(1);
  await advance(30_000);
  expectRequests(2);
  visibility('hidden');
  visibility('visible');
  await advance();
  expectRequests(3);
  await advance(30_000);
  expectRequests(4);
});

test('leaving Home aborts the refresh and stops polling and visibility refreshes', async () => {
  await home();
  const counts = deferred<ReturnType<typeof makeStats>>();
  vi.mocked(stats).mockReturnValueOnce(counts.promise);
  const rows = await startRefresh();
  const listSignal = vi.mocked(list).mock.calls[1][0];
  const statsSignal = vi.mocked(stats).mock.calls[1][0];
  expect(listSignal?.aborted).toBe(false);
  expect(statsSignal?.aborted).toBe(false);
  screen.getByRole('link', { name: 'Feeds' }).click();
  await advance();
  expect(screen.getByText('No feeds yet')).toBeVisible();
  expect(listSignal?.aborted).toBe(true);
  expect(statsSignal?.aborted).toBe(true);
  rows.resolve([due]);
  counts.resolve(makeStats());
  await advance();
  await advance(60_000);
  visibility('hidden');
  visibility('visible');
  await advance();
  expectRequests(2);
});
