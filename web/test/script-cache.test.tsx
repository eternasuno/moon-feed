import { screen, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError, getSettings } from '../src/api/client';
import * as scripts from '../src/api/scripts';
import type { CachePage } from '../src/api/types';
import {
  deferred,
  makeScriptDetail,
  makeSettings,
  mockScriptDetail,
  now,
} from './fixtures';
import { renderApp } from './render';

const script = makeScriptDetail({ cache_mib: 12 });
const mib = 1024 * 1024;
const first = { id: 'a', key: 'news:1', size_bytes: 2 * mib, created_at: now };
const second = { ...first, id: 'b', key: 'sports:1', size_bytes: mib };
const page: CachePage = {
  entries: [first, second],
  total_count: 2,
  total_bytes: 3 * mib,
  next_after: null,
};
const empty: CachePage = {
  entries: [],
  total_count: 0,
  total_bytes: 0,
  next_after: null,
};
const failure = new ApiError('internal', 'Failed', 500);
const checkbox = (name: string) => screen.getByRole('checkbox', { name });
const selectAll = () => checkbox('Select all loaded entries');
const button = (name: string) => screen.getByRole('button', { name });
const expectNoSelection = () => {
  expect(screen.queryByText(/^\d+ selected$/)).not.toBeInTheDocument();
  expect(
    screen.queryByRole('button', { name: 'Delete selected' })
  ).not.toBeInTheDocument();
};

const openCache = async (initial = page, detail = script) => {
  mockScriptDetail(detail);
  vi.mocked(scripts.listCache).mockResolvedValue(initial);
  const { user } = renderApp(`/scripts/${detail.id}`);
  const tab = await screen.findByRole('tab', { name: 'Cache' });
  expect(scripts.listCache).not.toHaveBeenCalled();
  await user.click(tab);
  await screen.findByText(/MiB used ·/);

  return user;
};

test('omits Cache on a new script', async () => {
  renderApp('/scripts/new');
  await screen.findByRole('tab', { name: 'Settings' });
  expect(screen.queryByRole('tab', { name: 'Cache' })).not.toBeInTheDocument();
  expect(scripts.listCache).not.toHaveBeenCalled();
});

test('loads Cache on opening and shows usage against the script limit', async () => {
  await openCache();
  expect(scripts.listCache).toHaveBeenCalledExactlyOnceWith(
    script.id,
    '',
    null,
    expect.any(AbortSignal)
  );
  expect(screen.getByText('3 MiB of 12 MiB used · 2 entries')).toBeVisible();
});

test('uses the global cache limit and singular entry count', async () => {
  vi.mocked(getSettings).mockResolvedValue({
    ...makeSettings(),
    default_cache_mib: 75,
  });
  await openCache(
    { ...page, entries: [first], total_bytes: 2 * mib, total_count: 1 },
    { ...script, cache_mib: null }
  );
  expect(screen.getByText('2 MiB of 75 MiB used · 1 entry')).toBeVisible();
});

test('explains why a cache may still be empty', async () => {
  await openCache(empty);
  expect(
    screen.getByText('No cache entries yet. Trial runs do not write the cache.')
  ).toBeVisible();
});

test('debounces prefix searches without saving or dirtying the script', async () => {
  const user = await openCache();
  vi.mocked(scripts.listCache).mockResolvedValue({ ...page, entries: [] });
  const search = screen.getByRole('textbox', { name: 'Key prefix' });
  vi.useFakeTimers();
  try {
    await user.type(search, 'missing{Enter}');
    await vi.advanceTimersByTimeAsync(349);
    expect(scripts.listCache).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(scripts.listCache).toHaveBeenCalledTimes(2);
    expect(scripts.listCache).toHaveBeenLastCalledWith(
      script.id,
      'missing',
      null,
      expect.any(AbortSignal)
    );
  } finally {
    vi.useRealTimers();
  }
  expect(await screen.findByText('No matching cache entries.')).toBeVisible();
  expect(screen.queryByText('Unsaved draft')).not.toBeInTheDocument();
  expect(scripts.update).not.toHaveBeenCalled();
  expect(scripts.create).not.toHaveBeenCalled();
});

test('selects only loaded rows and keeps them selected when appending', async () => {
  const user = await openCache({
    ...page,
    entries: [first],
    next_after: 'more',
  });
  vi.mocked(scripts.listCache).mockResolvedValue({
    ...page,
    entries: [second],
  });
  expectNoSelection();
  await user.click(selectAll());
  expect(screen.getByText('1 selected')).toBeVisible();
  expect(button('Delete selected')).toBeVisible();
  await user.click(button('Load more'));
  expect(await screen.findByText(second.key)).toBeVisible();
  expect(scripts.listCache).toHaveBeenLastCalledWith(
    script.id,
    '',
    'more',
    expect.any(AbortSignal)
  );
  expect(checkbox('Select news:1')).toBeChecked();
  expect(checkbox('Select sports:1')).not.toBeChecked();
  expect(selectAll()).toHaveProperty('indeterminate', true);
  expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull();
});

test('clears partial selection when filtering even if the key still matches', async () => {
  const user = await openCache();
  await user.click(selectAll());
  expect(checkbox('Select news:1')).toBeChecked();
  expect(checkbox('Select sports:1')).toBeChecked();
  expect(screen.getByText('2 selected')).toBeVisible();
  await user.click(checkbox('Select sports:1'));
  expect(selectAll()).toHaveProperty('indeterminate', true);
  vi.mocked(scripts.listCache).mockResolvedValue({ ...page, entries: [first] });
  vi.useFakeTimers();
  try {
    const search = screen.getByRole('textbox', { name: 'Key prefix' });
    await user.type(search, 'news');
    await vi.advanceTimersByTimeAsync(350);
  } finally {
    vi.useRealTimers();
  }
  expect(scripts.listCache).toHaveBeenLastCalledWith(
    script.id,
    'news',
    null,
    expect.any(AbortSignal)
  );
  expect(await screen.findByText(first.key)).toBeVisible();
  expect(checkbox('Select news:1')).not.toBeChecked();
  expectNoSelection();
});

test('fetches a value once across expansions and reports truncation', async () => {
  const user = await openCache();
  const value = '<article>preview</article>';
  vi.mocked(scripts.getCacheEntry).mockResolvedValue({
    ...first,
    value,
    truncated: true,
  });
  expect(scripts.getCacheEntry).not.toHaveBeenCalled();
  const key = screen.getByText(first.key);
  await user.click(key);
  expect(await screen.findByText(value)).toBeVisible();
  expect(screen.getByText('Truncated, 2 MiB total')).toBeVisible();
  await user.click(key);
  await user.click(key);
  expect(screen.getByText(value)).toBeVisible();
  expect(scripts.getCacheEntry).toHaveBeenCalledExactlyOnceWith(
    script.id,
    first.id,
    expect.any(AbortSignal)
  );
});

test('retries a failed value request in the row', async () => {
  const user = await openCache();
  vi.mocked(scripts.getCacheEntry)
    .mockRejectedValueOnce(failure)
    .mockResolvedValue({ ...second, value: 'complete', truncated: false });
  await user.click(screen.getByText(second.key));
  expect(await screen.findByText('A server error occurred.')).toBeVisible();
  await user.click(button('Retry'));
  expect(await screen.findByText('complete')).toBeVisible();
  expect(screen.queryByText(/Truncated,/)).not.toBeInTheDocument();
  expect(scripts.getCacheEntry).toHaveBeenLastCalledWith(
    script.id,
    second.id,
    expect.any(AbortSignal)
  );
});

const startDelete = async () => {
  const user = await openCache();
  await user.click(selectAll());
  await user.click(button('Delete selected'));
  const dialog = await screen.findByRole('dialog', {
    name: 'Delete 2 cache entries?',
  });
  const confirm = within(dialog).getByRole('button', { name: 'Delete' });
  const cancel = within(dialog).getByRole('button', { name: 'Cancel' });

  return { user, dialog, confirm, cancel };
};

test('explains recomputation and allows canceling deletion', async () => {
  const { user, dialog, cancel } = await startDelete();
  expect(dialog).toHaveTextContent('The next run recomputes these values.');
  await user.click(cancel);
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  expect(scripts.deleteCacheEntries).not.toHaveBeenCalled();
  expect(screen.getByText('2 selected')).toBeVisible();
});

test('blocks repeated deletion and reloads the first page after success', async () => {
  const { user, confirm, cancel } = await startDelete();
  const pending = deferred<{ deleted: number }>();
  vi.mocked(scripts.deleteCacheEntries).mockReturnValue(pending.promise);
  vi.mocked(scripts.listCache).mockResolvedValue(empty);
  await user.click(confirm);
  expect(confirm).toBeDisabled();
  expect(cancel).toBeDisabled();
  await user.click(confirm);
  expect(scripts.listCache).toHaveBeenCalledTimes(1);
  expect(scripts.deleteCacheEntries).toHaveBeenCalledExactlyOnceWith(
    script.id,
    [first.id, second.id],
    expect.any(AbortSignal)
  );
  pending.resolve({ deleted: 2 });
  expect(await screen.findByText('Deleted 2 cache entries.')).toBeVisible();
  expect(await screen.findByText(/No cache entries yet/)).toBeVisible();
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  expectNoSelection();
  expect(scripts.listCache).toHaveBeenCalledTimes(2);
  expect(scripts.listCache).toHaveBeenLastCalledWith(
    script.id,
    '',
    null,
    expect.any(AbortSignal)
  );
});

test('reports the actual deletion count when an entry was already gone', async () => {
  const { user, confirm } = await startDelete();
  vi.mocked(scripts.deleteCacheEntries).mockResolvedValue({ deleted: 1 });
  vi.mocked(scripts.listCache).mockResolvedValue(empty);
  await user.click(confirm);
  expect(await screen.findByText('Deleted 1 cache entry.')).toBeVisible();
});

test('keeps the dialog open with the deletion error', async () => {
  const { user, dialog, confirm } = await startDelete();
  vi.mocked(scripts.deleteCacheEntries).mockRejectedValue(failure);
  await user.click(confirm);
  expect(
    await within(dialog).findByText('A server error occurred.')
  ).toBeVisible();
  expect(dialog).toBeVisible();
  expect(confirm).toBeEnabled();
  expect(scripts.listCache).toHaveBeenCalledTimes(1);
});
