import { screen, waitFor, within } from '@testing-library/dom';
import { flush } from 'solid-js';
import { expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { create, list, remove, update } from '../src/api/subscriptions';
import { makeSubscription } from './fixtures';
import { renderApp } from './render';

test('adds a subscription with a server-provided name', async () => {
  const subscription = makeSubscription({ max_items: 12 });
  vi.mocked(list).mockResolvedValueOnce([]).mockResolvedValue([subscription]);
  vi.mocked(create).mockResolvedValue(subscription);
  const { user } = renderApp('/subscriptions');

  expect(await screen.findByText('No subscriptions yet')).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Add subscription' }));
  const dialog = await screen.findByRole('dialog', {
    name: 'Add subscription',
  });
  const editor = within(dialog);
  await user.type(
    editor.getByRole('textbox', { name: 'Subscription URL' }),
    subscription.url
  );
  await user.click(
    editor.getByRole('checkbox', {
      name: 'Use the global setting (20 items)',
    })
  );
  const maxItems = editor.getByRole('spinbutton', { name: 'Maximum items' });
  expect(maxItems).toHaveValue(20);
  await user.clear(maxItems);
  await user.type(maxItems, '12');
  await user.click(editor.getByRole('button', { name: 'Save subscription' }));

  expect(
    await screen.findByRole('heading', { name: subscription.name })
  ).toBeVisible();
  expect(screen.getByText(subscription.url)).toBeVisible();
  expect(screen.getByText('12 items')).toBeVisible();
  expect(screen.getByText('Subscription saved.')).toBeVisible();
  expect(dialog).not.toBeInTheDocument();
  expect(create).toHaveBeenCalledExactlyOnceWith(
    { url: subscription.url, max_items: 12 },
    expect.any(AbortSignal)
  );
});

test('edits a subscription and keeps the draft on field validation errors', async () => {
  const initial = makeSubscription();
  const changed = makeSubscription({
    name: 'Renamed',
    url: 'https://example.com/updated.xml',
  });
  vi.mocked(list).mockResolvedValueOnce([initial]).mockResolvedValue([changed]);
  vi.mocked(update)
    .mockRejectedValueOnce(
      new ApiError('validation', 'Feed is unavailable', 400, 'url')
    )
    .mockResolvedValueOnce(changed);
  const { user } = renderApp('/subscriptions');
  await user.click(
    await screen.findByRole('button', { name: 'Edit Example News' })
  );
  const editor = within(await screen.findByRole('dialog', { name: 'Edit' }));
  const name = editor.getByRole('textbox', { name: 'Name (optional)' });
  const url = editor.getByRole('textbox', { name: 'Subscription URL' });
  const save = editor.getByRole('button', { name: 'Save subscription' });
  expect(editor.getByRole('spinbutton')).toHaveValue(initial.max_items);

  await user.clear(name);
  await user.type(name, changed.name);
  await user.click(save);
  expect(await editor.findByRole('alert')).toHaveTextContent(
    'Feed is unavailable'
  );
  expect(url).toHaveAttribute('aria-invalid', 'true');
  expect(name).toHaveValue(changed.name);

  await user.clear(url);
  await user.type(url, changed.url);
  flush();
  expect(url).not.toHaveAttribute('aria-invalid');
  await user.click(save);
  expect(
    await screen.findByRole('heading', { name: changed.name })
  ).toBeVisible();
  expect(update).toHaveBeenNthCalledWith(
    2,
    initial.id,
    { url: changed.url, name: changed.name, max_items: 20 },
    expect.any(AbortSignal)
  );
});

test('lists affected scripts and the output timing before deleting', async () => {
  const subscription = makeSubscription({
    max_items: null,
    used_by: [
      { id: 'first', name: 'Daily headlines' },
      { id: 'second', name: 'Evening digest' },
    ],
  });
  vi.mocked(list).mockResolvedValueOnce([subscription]).mockResolvedValue([]);
  vi.mocked(remove).mockResolvedValue(undefined);
  const { user } = renderApp('/subscriptions');
  expect(
    await screen.findByRole('link', { name: 'Daily headlines' })
  ).toHaveAttribute('href', '/scripts/first');
  expect(screen.getByText('Evening digest')).toBeVisible();
  expect(screen.getByText('20 items (global)')).toBeVisible();
  const opener = screen.getByRole('button', { name: 'Delete Example News' });
  await user.click(opener);
  const dialog = await screen.findByRole('dialog', {
    name: 'Delete Example News',
  });
  const confirmation = within(dialog);
  expect(
    confirmation.getAllByRole('listitem').map((item) => item.textContent)
  ).toEqual(['Daily headlines', 'Evening digest']);
  expect(dialog).toHaveAccessibleDescription(
    'Their outputs change only after their next successful run.'
  );
  await user.click(confirmation.getByRole('button', { name: 'Cancel' }));
  await waitFor(() => expect(dialog).not.toBeInTheDocument());
  expect(remove).not.toHaveBeenCalled();

  await user.click(opener);
  const reopened = within(
    await screen.findByRole('dialog', { name: 'Delete Example News' })
  );
  await user.click(reopened.getByRole('button', { name: 'Delete' }));
  expect(await screen.findByText('No subscriptions yet')).toBeVisible();
  expect(screen.getByText('Subscription deleted.')).toBeVisible();
  expect(remove).toHaveBeenCalledExactlyOnceWith(
    subscription.id,
    expect.any(AbortSignal)
  );
});

test('retries a failed subscription list request', async () => {
  const subscription = makeSubscription();
  vi.mocked(list)
    .mockRejectedValueOnce(new ApiError('internal', 'List failed', 500))
    .mockResolvedValueOnce([subscription]);
  const { user } = renderApp('/subscriptions');

  expect(await screen.findByText('Could not load')).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Retry' }));
  expect(
    await screen.findByRole('heading', { name: subscription.name })
  ).toBeVisible();
  expect(list).toHaveBeenCalledTimes(2);
});
