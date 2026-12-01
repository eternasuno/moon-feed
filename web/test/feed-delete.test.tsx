import { screen, waitFor, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { deleteFeed, getFeed, getFeeds } from '../src/api/feeds';
import { makeFeed } from './fixtures';
import { renderApp } from './render';

const feed = makeFeed();

const settingsPath = '/feeds/feed-1/settings';

const openDeleteDialog = async (user: ReturnType<typeof renderApp>['user']) => {
  await user.click(await screen.findByRole('button', { name: 'Delete feed' }));
  const dialog = await screen.findByRole('dialog');
  expect(dialog).toHaveAttribute('open');

  return dialog;
};

test('opens the delete dialog and cancels without a request', async () => {
  vi.mocked(getFeed).mockResolvedValue(feed);
  const { user } = renderApp(settingsPath);
  const dialog = await openDeleteDialog(user);

  expect(
    within(dialog).getByText('Delete “Example News”? This cannot be undone.')
  ).toBeVisible();
  await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
  await waitFor(() => expect(dialog).not.toHaveAttribute('open'));
  expect(deleteFeed).toHaveBeenCalledTimes(0);
  expect(window.location.pathname).toBe(settingsPath);
});

test('deletes on confirmation and returns to the list', async () => {
  vi.mocked(getFeed).mockResolvedValue(feed);
  vi.mocked(getFeeds).mockResolvedValue([]);
  const { user } = renderApp(settingsPath);
  const dialog = await openDeleteDialog(user);

  expect(deleteFeed).toHaveBeenCalledTimes(0);
  await user.click(within(dialog).getByRole('button', { name: 'Delete feed' }));
  expect(await screen.findByText('No feeds yet')).toBeVisible();
  expect(window.location.pathname).toBe('/');
  expect(await screen.findByText('Deleted “Example News”.')).toBeVisible();
  expect(deleteFeed).toHaveBeenCalledExactlyOnceWith(
    feed.id,
    expect.any(AbortSignal)
  );
});

test('shows deletion failure and keeps the dialog open', async () => {
  vi.mocked(getFeed).mockResolvedValue(feed);
  vi.mocked(deleteFeed).mockRejectedValue(
    new ApiError('internal', 'disk full', 500)
  );
  const { user } = renderApp(settingsPath);
  const dialog = await openDeleteDialog(user);

  await user.click(within(dialog).getByRole('button', { name: 'Delete feed' }));

  expect(
    await within(dialog).findByText('A server error occurred.')
  ).toBeVisible();
  expect(dialog).toHaveAttribute('open');
  expect(deleteFeed).toHaveBeenCalledExactlyOnceWith(
    feed.id,
    expect.any(AbortSignal)
  );
  expect(window.location.pathname).toBe(settingsPath);
});
