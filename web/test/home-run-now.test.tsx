import { screen, within } from '@testing-library/dom';
import { flush } from 'solid-js';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { list, runNow, stats } from '../src/api/scripts';
import {
  deferred,
  makeScript,
  makeScriptDetail,
  mockScriptDetail,
  now,
} from './fixtures';
import { renderApp } from './render';

const script = makeScript();
const button = { name: `Run ${script.name} now` };
const confirmation =
  'Queued. The scheduler checks about every 5 minutes. The script will start when a slot is available.';

beforeEach(() => {
  vi.useFakeTimers({ now, toFake: ['Date', 'setInterval', 'clearInterval'] });
  vi.mocked(list).mockResolvedValue([script]);
});

afterEach(() => {
  vi.useRealTimers();
});

test('queues a run and shows the newly due badge before the clock ticks', async () => {
  vi.mocked(runNow).mockResolvedValue(undefined);
  const { user } = renderApp('/');
  const run = await screen.findByRole('button', button);
  expect(screen.queryByText('Queued')).not.toBeInTheDocument();
  vi.setSystemTime(now + 5000);
  vi.mocked(list).mockResolvedValue([{ ...script, next_run_at: now + 5000 }]);
  await user.click(run);

  expect(runNow).toHaveBeenCalledExactlyOnceWith(
    script.id,
    expect.any(AbortSignal)
  );
  const notices = within(screen.getByRole('region', { name: 'Notifications' }));
  expect(await notices.findByText(confirmation)).toBeVisible();
  expect(list).toHaveBeenCalledTimes(2);
  expect(stats).toHaveBeenCalledTimes(2);
  expect(
    within(screen.getByRole('region', { name: 'Scripts' })).getByText('Queued')
  ).toBeVisible();
  expect(run).toBeDisabled();
  expect(run).toHaveAccessibleDescription('Already queued');
});

test.each([
  [makeScript({ status: 'paused', next_run_at: null }), 'Script is paused'],
  [makeScript({ state: 'running', started_at: now }), 'Already running'],
  [makeScript({ next_run_at: now - 1 }), 'Already queued'],
] as const)('disables run with an explanation for %o', async (row, reason) => {
  vi.mocked(list).mockResolvedValue([row]);
  renderApp('/');
  const run = await screen.findByRole('button', button);
  expect(run).toBeDisabled();
  expect(run).toHaveAccessibleDescription(reason);
  expect(run.parentElement).toHaveAttribute('title', reason);
});

test('reports a conflict and refreshes the script and stats', async () => {
  vi.mocked(runNow).mockRejectedValue(new ApiError('conflict', 'Changed', 409));
  const { user } = renderApp('/');
  await user.click(await screen.findByRole('button', button));
  const notices = within(screen.getByRole('region', { name: 'Notifications' }));
  expect(
    await notices.findByText('The script’s state changed (paused or running).')
  ).toBeVisible();
  expect(list).toHaveBeenCalledTimes(2);
  expect(stats).toHaveBeenCalledTimes(2);
  expect(screen.getByRole('button', button)).toBeEnabled();
});

test('keeps the run busy across filtering and ignores repeated clicks', async () => {
  const post = deferred<void>();
  vi.mocked(runNow).mockReturnValue(post.promise);
  const { user } = renderApp('/');
  const run = await screen.findByRole('button', button);
  await user.click(run);
  expect(run).toBeDisabled();
  expect(run).toHaveAttribute('aria-busy', 'true');
  await user.click(run);
  await user.click(screen.getByRole('button', { name: 'Failed 0' }));
  expect(screen.queryByRole('button', button)).not.toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'All 1' }));
  const restored = screen.getByRole('button', button);
  expect(restored).toBeDisabled();
  expect(restored).toHaveAttribute('aria-busy', 'true');
  await user.click(restored);
  expect(runNow).toHaveBeenCalledTimes(1);
  post.resolve();
  expect(await screen.findByText(confirmation)).toBeVisible();
  expect(restored).toBeEnabled();
  expect(restored).not.toHaveAttribute('aria-busy', 'true');
});

test('ignores a run that completes after leaving Home', async () => {
  const post = deferred<void>();
  vi.mocked(runNow).mockReturnValue(post.promise);
  const { user } = renderApp('/');
  await user.click(await screen.findByRole('button', button));
  expect(runNow).toHaveBeenCalledTimes(1);
  const signal = vi.mocked(runNow).mock.calls[0][1];
  expect(signal?.aborted).toBe(false);
  await user.click(screen.getByRole('link', { name: 'Feeds' }));
  expect(await screen.findByText('No feeds yet')).toBeVisible();
  expect(signal?.aborted).toBe(true);
  post.resolve();
  await post.promise;
  flush();
  expect(
    screen.getByRole('region', { name: 'Notifications' })
  ).toBeEmptyDOMElement();
  expect(list).toHaveBeenCalledTimes(1);
});

test('shows overdue idle scripts as Queued only on Home and prioritizes Running', async () => {
  const overdue = makeScriptDetail({ next_run_at: now - 1 });
  mockScriptDetail(overdue);
  vi.mocked(list).mockResolvedValue([
    overdue,
    makeScript({
      id: 'live',
      name: 'Live',
      state: 'running',
      started_at: now,
      next_run_at: now - 1,
    }),
  ]);
  const { user } = renderApp('/');
  const link = await screen.findByRole('link', { name: overdue.name });
  expect(link.closest('li')).toHaveTextContent('Queued');
  const live = screen.getByRole('link', { name: 'Live' }).closest('li');
  expect(live).toHaveTextContent('Running');
  expect(live).not.toHaveTextContent('Queued');
  await user.click(link);
  expect(
    await screen.findByRole('heading', { name: overdue.name })
  ).toBeVisible();
  expect(screen.getByText('Succeeded')).toBeVisible();
  expect(screen.queryByText('Queued')).not.toBeInTheDocument();
});
