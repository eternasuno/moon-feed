import { screen, within } from '@testing-library/dom';
import { assert, beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { getFeed, getFeedItems } from '../src/api/feeds';
import { makeFeed, makeTracked, now } from './fixtures';
import { renderApp } from './render';

const feedPath = '/feeds/feed-1';

const feed = makeFeed({
  name: 'Evening Edition',
  feed_url: 'https://reader.example.org/feeds/feed-1.xml',
});

const firstItemUrl = 'https://example.com/posts/1';

const items = [
  makeTracked('first', 1, 'processed', {
    title: 'First post',
    link: firstItemUrl,
  }),
  makeTracked('unsafe', 2, 'processed', {
    title: 'Unsafe post',
    link: 'javascript:void(0)',
  }),
  makeTracked('processing', 3, 'processing'),
  makeTracked('failed', 4, 'failed', { title: 'Failed post' }),
  makeTracked('last', 5, 'processed', { title: 'Last post' }),
];

beforeEach(() => {
  vi.mocked(getFeed).mockResolvedValue(feed);
  vi.mocked(getFeedItems).mockResolvedValue(items);
});

const metaValue = (label: string) =>
  screen.getByText(label, { selector: 'dt' }).nextElementSibling;

test('shows the healthy feed header and RSS links', async () => {
  renderApp(feedPath);

  expect(
    await screen.findByRole('heading', { level: 1, name: feed.name })
  ).toBeVisible();
  expect(screen.getByText('Healthy')).toBeVisible();
  expect(screen.getByRole('link', { name: feed.source.value })).toHaveAttribute(
    'href',
    feed.source.value
  );
  expect(screen.getByRole('textbox', { name: 'Output RSS URL' })).toHaveValue(
    feed.feed_url
  );
  const open = screen.getByRole('link', { name: 'Open RSS' });
  expect(open).toHaveAttribute('href', feed.feed_url);
  expect(open).toHaveAttribute('target', '_blank');
  expect(open.getAttribute('rel')?.split(/\s+/)).toContain('noopener');
});

test('copies the output RSS URL and confirms with a toast', async () => {
  const { user } = renderApp(feedPath);
  const copy = await screen.findByRole('button', { name: 'Copy RSS URL' });
  await navigator.clipboard.writeText('previous clipboard contents');

  await user.click(copy);

  expect(await navigator.clipboard.readText()).toBe(feed.feed_url);
  expect(await screen.findByText('Copied to the clipboard.')).toBeVisible();
});

test('reports the last fetch error in the health badge and alert', async () => {
  const message = 'upstream returned 500';
  vi.mocked(getFeed).mockResolvedValue(
    makeFeed({ state: { ...feed.state, last_error: message } })
  );
  renderApp(feedPath);

  const alert = within(await screen.findByRole('alert'));
  expect(alert.getByText('The last fetch failed')).toBeVisible();
  expect(alert.getByText(message)).toBeVisible();
  expect(screen.getByText('Fetch failed')).toBeVisible();
});

test('shows processing, missing success, and fetch times', async () => {
  vi.mocked(getFeed).mockResolvedValue(
    makeFeed({
      processing: 7,
      state: {
        ...feed.state,
        last_success_at: null,
        next_fetch_at: feed.state.next_fetch_at + 10_000,
      },
    })
  );
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(now);
  try {
    renderApp(feedPath);

    await screen.findByText('Last success');
    expect(metaValue('Processing')).toHaveTextContent(/^7$/);
    expect(metaValue('Last success')).toHaveTextContent(/^Never$/);
    expect(metaValue('Last fetch')).toHaveTextContent(/^30 minutes ago$/);
    expect(metaValue('Next fetch')).toHaveTextContent(/^in 30 minutes$/);
  } finally {
    vi.useRealTimers();
  }
});

test('links to all feed sections and marks Items as current', async () => {
  renderApp(feedPath);

  const tabs = within(
    await screen.findByRole('navigation', { name: 'Feed sections' })
  );
  const itemsTab = tabs.getByRole('link', { name: 'Items' });
  expect(itemsTab).toHaveAttribute('href', feedPath);
  expect(itemsTab).toHaveAttribute('aria-current', 'page');
  expect(tabs.getByRole('link', { name: 'Script' })).toHaveAttribute(
    'href',
    `${feedPath}/script`
  );
  expect(tabs.getByRole('link', { name: 'Settings' })).toHaveAttribute(
    'href',
    `${feedPath}/settings`
  );
});

test('renders ordered items with safe links and fallback titles', async () => {
  renderApp(feedPath);

  const first = await screen.findByRole('link', { name: 'First post' });
  const list = first.closest('ol');
  assert(list);
  const rows = within(list).getAllByRole('listitem');
  expect(rows).toHaveLength(5);
  expect(rows[0]).toHaveTextContent('First post');
  expect(rows[1]).toHaveTextContent('Unsafe post');
  expect(rows[2]).toHaveTextContent('(untitled)');
  expect(rows[2]).toHaveTextContent('Processing');
  expect(rows[3]).toHaveTextContent('Failed post');
  expect(rows[4]).toHaveTextContent('Last post');
  expect(first).toHaveAttribute('href', firstItemUrl);
  expect(first).toHaveAttribute('target', '_blank');
  expect(within(list).queryByRole('link', { name: 'Unsafe post' })).toBeNull();
  expect(within(list).queryByRole('link', { name: '(untitled)' })).toBeNull();
});

test('filters by status and discloses the failed item error', async () => {
  const { user } = renderApp(feedPath);
  const filters = within(
    await screen.findByRole('group', { name: 'Filter items by status' })
  );
  const all = filters.getByRole('button', { name: 'All 5' });
  const failed = filters.getByRole('button', { name: 'Failed 1' });
  expect(filters.getByRole('button', { name: 'Processed 3' })).toBeVisible();
  expect(filters.getByRole('button', { name: 'Processing 1' })).toBeVisible();
  expect(filters.getAllByRole('button')).toHaveLength(4);
  expect(all).toHaveAttribute('aria-pressed', 'true');
  const item = screen.getByRole('link', { name: 'Failed post' });
  const list = item.closest('ol');
  assert(list);
  expect(within(list).getAllByRole('listitem')).toHaveLength(5);

  await user.click(failed);

  expect(failed).toHaveAttribute('aria-pressed', 'true');
  expect(all).toHaveAttribute('aria-pressed', 'false');
  const rows = within(list).getAllByRole('listitem');
  expect(rows).toHaveLength(1);
  const row = within(rows[0]);
  expect(row.getByRole('link', { name: 'Failed post' })).toBeVisible();
  expect(row.getByText('Retried on the next fetch.')).toBeVisible();
  const error = row.getByText('script:3: boom');
  expect(error).not.toBeVisible();

  await user.click(row.getByText('Error details', { selector: 'summary' }));

  expect(error).toBeVisible();
});

test('refreshes the items endpoint and displays the new response', async () => {
  const { user } = renderApp(feedPath);
  const first = await screen.findByRole('link', { name: 'First post' });
  expect(first).toBeVisible();
  expect(getFeedItems).toHaveBeenCalledExactlyOnceWith(
    feed.id,
    expect.any(AbortSignal)
  );
  vi.mocked(getFeedItems).mockResolvedValue([
    makeTracked('new', 1, 'processed', { title: 'Refreshed post' }),
  ]);

  await user.click(screen.getByRole('button', { name: 'Refresh' }));

  expect(
    await screen.findByRole('link', { name: 'Refreshed post' })
  ).toBeVisible();
  expect(first).not.toBeInTheDocument();
  expect(getFeedItems).toHaveBeenCalledTimes(2);
  expect(getFeedItems).toHaveBeenNthCalledWith(
    2,
    feed.id,
    expect.any(AbortSignal)
  );
});

test('keeps Refresh available while the feed has no items yet', async () => {
  vi.mocked(getFeedItems).mockResolvedValue([]);
  const { user } = renderApp(feedPath);
  const empty = await screen.findByText(
    'No items yet. They appear here after the first fetch.'
  );
  expect(empty).toBeVisible();
  vi.mocked(getFeedItems).mockResolvedValue([
    makeTracked('first', 0, 'processed', { title: 'Arrived post' }),
  ]);

  await user.click(screen.getByRole('button', { name: 'Refresh' }));

  expect(
    await screen.findByRole('link', { name: 'Arrived post' })
  ).toBeVisible();
  expect(getFeedItems).toHaveBeenCalledTimes(2);
  expect(getFeedItems).toHaveBeenNthCalledWith(
    2,
    feed.id,
    expect.any(AbortSignal)
  );
});

test('offers Retry when the feed returns 404', async () => {
  vi.mocked(getFeed).mockRejectedValue(
    new ApiError('not_found', 'feed not found', 404)
  );
  renderApp(feedPath);

  expect(await screen.findByText('Could not load')).toBeVisible();
  expect(
    screen.getByText('The requested resource was not found.')
  ).toBeVisible();
  expect(screen.getByRole('button', { name: 'Retry' })).toBeVisible();
});
