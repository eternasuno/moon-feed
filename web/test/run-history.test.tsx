import { screen, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import * as scripts from '../src/api/scripts';
import type { RunSummary } from '../src/api/types';
import { makeScriptDetail, now } from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail();

const failedRun: RunSummary = {
  id: 'run-2',
  started_at: now - 60_000,
  finished_at: now - 57_500,
  status: 'failed',
  error: 'upstream timeout',
  item_count: null,
};

const succeededRun: RunSummary = {
  id: 'run-1',
  started_at: now - 3_600_000,
  finished_at: now - 3_599_000,
  status: 'succeeded',
  error: '',
  item_count: 0,
};

test('lists the run history and loads logs when a run is expanded', async () => {
  vi.mocked(scripts.get).mockResolvedValue(detail);
  vi.mocked(scripts.listRuns).mockResolvedValue([failedRun, succeededRun]);
  vi.mocked(scripts.getRun).mockResolvedValue({
    ...failedRun,
    logs: ['fetching', 'gave up'],
  });
  const { user } = renderApp(`/scripts/${detail.id}`);

  expect(scripts.listRuns).not.toHaveBeenCalled();
  await user.click(await screen.findByRole('tab', { name: 'Run history' }));
  const history = await screen.findByRole('list', { name: 'Run history' });
  const [failed, succeeded] = within(history).getAllByRole('listitem');
  expect(within(history).getAllByRole('listitem')).toHaveLength(2);
  expect(failed).toHaveTextContent('Failed');
  expect(failed).toHaveTextContent('took 2.5 s');
  expect(failed).toHaveTextContent('upstream timeout');
  expect(failed).not.toHaveTextContent('items');
  expect(succeeded).toHaveTextContent('Succeeded');
  expect(succeeded).toHaveTextContent('took 1 s');
  expect(succeeded).toHaveTextContent('0 items');
  expect(scripts.listRuns).toHaveBeenCalledWith(
    detail.id,
    expect.any(AbortSignal)
  );
  expect(scripts.getRun).not.toHaveBeenCalled();

  await user.click(within(failed).getByText('upstream timeout'));

  const logs = await within(failed).findByRole('region', { name: 'Run logs' });
  expect(logs).toHaveTextContent('fetching gave up');
  expect(scripts.getRun).toHaveBeenCalledExactlyOnceWith(
    detail.id,
    'run-2',
    expect.any(AbortSignal)
  );
});

test('shows an empty run history', async () => {
  vi.mocked(scripts.get).mockResolvedValue(detail);
  const { user } = renderApp(`/scripts/${detail.id}`);
  await user.click(await screen.findByRole('tab', { name: 'Run history' }));

  expect(await screen.findByText('No scheduled runs yet.')).toBeVisible();
});

test('a new script has no run history', async () => {
  renderApp('/scripts/new');

  expect(await screen.findByLabelText('Lua script')).toBeInTheDocument();
  expect(
    screen.queryByRole('tab', { name: 'Run history' })
  ).not.toBeInTheDocument();
  expect(scripts.listRuns).not.toHaveBeenCalled();
});
