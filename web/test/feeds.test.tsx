import { screen, waitFor, within } from '@testing-library/dom';
import { flush } from 'solid-js';
import { expect, test, vi } from 'vitest';
import { ApiError, getSettings } from '../src/api/client';
import { create, list, remove, update } from '../src/api/feeds';
import { makeFeed, makeSettings } from './fixtures';
import { renderApp } from './render';

const globalMaxItems = 37;

const useGlobal = (editor: ReturnType<typeof within>) =>
  editor.getByRole('switch', {
    name: 'Use global default for Maximum items',
  });

const exerciseInheritedLimit = async (
  editor: ReturnType<typeof within>,
  user: ReturnType<typeof renderApp>['user']
) => {
  const maxItems = editor.getByRole('spinbutton', { name: 'Maximum items' });

  expect(maxItems).toBeVisible();
  expect(maxItems).toBeDisabled();
  expect(maxItems).toHaveValue(globalMaxItems);
  expect(useGlobal(editor)).toBeChecked();

  await user.click(useGlobal(editor));
  expect(maxItems).toBeEnabled();
  expect(maxItems).toHaveValue(globalMaxItems);
  await user.clear(maxItems);
  await user.type(maxItems, '14');
  expect(maxItems).toHaveValue(14);

  await user.click(useGlobal(editor));
  expect(maxItems).toBeDisabled();
  expect(maxItems).toHaveValue(globalMaxItems);

  await user.click(useGlobal(editor));
  expect(maxItems).toHaveValue(14);
  await user.click(useGlobal(editor));
};

test('adds a feed with a server-provided name', async () => {
  const feed = makeFeed({ max_items: 12 });
  vi.mocked(list).mockResolvedValueOnce([]).mockResolvedValue([feed]);
  vi.mocked(create).mockResolvedValue(feed);
  const { user } = renderApp('/feeds');

  expect(await screen.findByText('No feeds yet')).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Add feed' }));
  const dialog = await screen.findByRole('dialog', {
    name: 'Add feed',
  });
  const editor = within(dialog);
  await user.type(editor.getByRole('textbox', { name: 'Feed URL' }), feed.url);
  const maxItems = editor.getByRole('spinbutton', { name: 'Maximum items' });
  expect(maxItems).toBeDisabled();
  await user.click(useGlobal(editor));
  await user.clear(maxItems);
  await user.type(maxItems, '12');
  expect(maxItems).toHaveValue(12);
  await user.click(editor.getByRole('button', { name: /^Save feed/ }));

  expect(await screen.findByRole('heading', { name: feed.name })).toBeVisible();
  expect(screen.getByText(feed.url)).toBeVisible();
  expect(screen.getByText('12 items')).toBeVisible();
  expect(screen.getByText('Feed saved.')).toBeVisible();
  expect(dialog).not.toBeInTheDocument();
  expect(create).toHaveBeenCalledExactlyOnceWith(
    { url: feed.url, max_items: 12 },
    expect.any(AbortSignal)
  );
});

test('requires a value while the item limit is custom', async () => {
  const feed = makeFeed({ max_items: null });
  vi.mocked(list).mockResolvedValueOnce([]).mockResolvedValue([feed]);
  vi.mocked(create).mockResolvedValue(feed);
  const { user } = renderApp('/feeds');
  await user.click(await screen.findByRole('button', { name: 'Add feed' }));
  const editor = within(
    await screen.findByRole('dialog', { name: 'Add feed' })
  );
  await user.type(editor.getByRole('textbox', { name: 'Feed URL' }), feed.url);
  const maxItems = editor.getByRole('spinbutton', { name: 'Maximum items' });
  const save = editor.getByRole('button', { name: /^Save feed/ });

  await user.click(useGlobal(editor));
  await user.clear(maxItems);
  await user.click(save);
  expect(maxItems).toBeInvalid();
  expect(create).not.toHaveBeenCalled();

  await user.click(useGlobal(editor));
  await user.click(save);
  expect(await screen.findByText('Feed saved.')).toBeVisible();
  expect(create).toHaveBeenCalledExactlyOnceWith(
    { url: feed.url, max_items: null },
    expect.any(AbortSignal)
  );
});

test('edits a feed and keeps the draft on field validation errors', async () => {
  const initial = makeFeed();
  const changed = makeFeed({
    name: 'Renamed',
    url: 'https://example.com/updated.xml',
  });
  vi.mocked(list).mockResolvedValueOnce([initial]).mockResolvedValue([changed]);
  vi.mocked(update)
    .mockRejectedValueOnce(
      new ApiError('validation', 'Feed is unavailable', 400, 'url')
    )
    .mockResolvedValueOnce(changed);
  const { user } = renderApp('/feeds');
  await user.click(
    await screen.findByRole('button', { name: 'Edit Example News' })
  );
  const editor = within(await screen.findByRole('dialog', { name: 'Edit' }));
  const name = editor.getByRole('textbox', { name: 'Name (optional)' });
  const url = editor.getByRole('textbox', { name: 'Feed URL' });
  const save = editor.getByRole('button', { name: /^Save feed/ });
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

test('adds a feed using the global item limit after editing a custom draft', async () => {
  const feed = makeFeed({ max_items: null });
  vi.mocked(getSettings).mockResolvedValue({
    ...makeSettings(),
    default_max_items: globalMaxItems,
  });
  vi.mocked(list).mockResolvedValueOnce([]).mockResolvedValue([feed]);
  vi.mocked(create).mockResolvedValue(feed);
  const { user } = renderApp('/feeds');

  await user.click(await screen.findByRole('button', { name: 'Add feed' }));
  const editor = within(
    await screen.findByRole('dialog', { name: 'Add feed' })
  );
  await user.type(editor.getByRole('textbox', { name: 'Feed URL' }), feed.url);
  await exerciseInheritedLimit(editor, user);
  await user.click(editor.getByRole('button', { name: /^Save feed/ }));

  expect(await screen.findByText('Feed saved.')).toBeVisible();
  expect(create).toHaveBeenCalledExactlyOnceWith(
    { url: feed.url, max_items: null },
    expect.any(AbortSignal)
  );
});

test('edits an inherited feed and saves the global item limit', async () => {
  const feed = makeFeed({ max_items: null });
  vi.mocked(getSettings).mockResolvedValue({
    ...makeSettings(),
    default_max_items: globalMaxItems,
  });
  vi.mocked(list).mockResolvedValue([feed]);
  vi.mocked(update).mockResolvedValue(feed);
  const { user } = renderApp('/feeds');

  await user.click(
    await screen.findByRole('button', { name: 'Edit Example News' })
  );
  const editor = within(await screen.findByRole('dialog', { name: 'Edit' }));
  const maxItems = editor.getByRole('spinbutton', { name: 'Maximum items' });

  expect(maxItems).toBeVisible();
  expect(maxItems).toBeDisabled();
  expect(maxItems).toHaveValue(globalMaxItems);
  expect(useGlobal(editor)).toBeChecked();

  await user.click(editor.getByRole('button', { name: /^Save feed/ }));

  expect(await screen.findByText('Feed saved.')).toBeVisible();
  expect(update).toHaveBeenCalledExactlyOnceWith(
    feed.id,
    { url: feed.url, name: feed.name, max_items: null },
    expect.any(AbortSignal)
  );
});

test('resets a saved maximum-items override to the global default', async () => {
  const feed = makeFeed({ max_items: 12 });
  const changed = { ...feed, max_items: null };
  vi.mocked(list).mockResolvedValueOnce([feed]).mockResolvedValue([changed]);
  vi.mocked(update).mockResolvedValue(changed);
  const { user } = renderApp('/feeds');

  await user.click(
    await screen.findByRole('button', { name: 'Edit Example News' })
  );
  const editor = within(await screen.findByRole('dialog', { name: 'Edit' }));
  const maxItems = editor.getByRole('spinbutton', { name: 'Maximum items' });
  expect(maxItems).toHaveValue(12);
  expect(useGlobal(editor)).not.toBeChecked();
  await user.click(useGlobal(editor));
  expect(maxItems).toBeDisabled();
  await user.click(editor.getByRole('button', { name: /^Save feed/ }));

  expect(await screen.findByText('Feed saved.')).toBeVisible();
  expect(update).toHaveBeenCalledExactlyOnceWith(
    feed.id,
    { url: feed.url, name: feed.name, max_items: null },
    expect.any(AbortSignal)
  );
});

test('lists affected scripts and the output timing before deleting', async () => {
  const feed = makeFeed({
    max_items: null,
    used_by: [
      { id: 'first', name: 'Daily headlines' },
      { id: 'second', name: 'Evening digest' },
    ],
  });
  vi.mocked(list).mockResolvedValueOnce([feed]).mockResolvedValue([]);
  vi.mocked(remove).mockResolvedValue(undefined);
  const { user } = renderApp('/feeds');
  expect(
    await screen.findByRole('link', { name: 'Daily headlines' })
  ).toHaveAttribute('href', '/scripts/first');
  expect(screen.getByText('Evening digest')).toBeVisible();
  expect(screen.getByText('20 items (global)')).toBeVisible();
  const opener = screen.getByRole('button', { name: 'Delete Example News' });
  await user.click(opener);
  const dialog = await screen.findByRole('dialog', {
    name: 'Delete “Example News”?',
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
    await screen.findByRole('dialog', { name: 'Delete “Example News”?' })
  );
  await user.click(reopened.getByRole('button', { name: 'Delete' }));
  expect(await screen.findByText('No feeds yet')).toBeVisible();
  expect(screen.getByText('Feed deleted.')).toBeVisible();
  expect(remove).toHaveBeenCalledExactlyOnceWith(
    feed.id,
    expect.any(AbortSignal)
  );
});

test('retries a failed feed list request', async () => {
  const feed = makeFeed();
  vi.mocked(list)
    .mockRejectedValueOnce(new ApiError('internal', 'List failed', 500))
    .mockResolvedValueOnce([feed]);
  const { user } = renderApp('/feeds');

  expect(await screen.findByRole('alert')).toHaveTextContent(
    'A server error occurred.'
  );
  await user.click(screen.getByRole('button', { name: 'Retry' }));
  expect(await screen.findByRole('heading', { name: feed.name })).toBeVisible();
  expect(list).toHaveBeenCalledTimes(2);
});
