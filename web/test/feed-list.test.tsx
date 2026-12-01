import { screen, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { getFeeds } from '../src/api/feeds';
import { makeFeed } from './fixtures';
import { renderApp } from './render';

const feeds = [
  makeFeed({ id: 'a', name: 'Alpha Weekly' }),
  makeFeed({
    id: 'b',
    name: 'Beta Daily',
    has_failed: true,
    source: { kind: 'rss_url', value: 'https://beta.example.org/rss' },
    state: {
      next_fetch_at: 0,
      last_fetch_at: 0,
      last_success_at: null,
      last_error: 'upstream returned 500',
    },
  }),
  makeFeed({ id: 'c', name: 'Gamma', has_failed: true, processing: 3 }),
];

test('summarizes feed health and lists every feed', async () => {
  vi.mocked(getFeeds).mockResolvedValue(feeds);
  renderApp('/');

  const statValue = (label: string) =>
    screen.getByText(label, { selector: 'dt' }).nextElementSibling?.textContent;
  expect(
    await screen.findByRole('link', { name: 'Alpha Weekly' })
  ).toHaveAttribute('href', '/feeds/a');
  expect(screen.getAllByRole('article')).toHaveLength(3);
  expect(statValue('Feeds')).toBe('3');
  expect(statValue('Healthy')).toBe('1');
  expect(statValue('Need attention')).toBe('2');
  expect(statValue('Items processing')).toBe('3');
  const beta = screen
    .getByRole('link', { name: 'Beta Daily' })
    .closest('article');
  expect(beta).not.toBeNull();
  expect(within(beta as HTMLElement).getByText('Fetch failed')).toBeVisible();
  expect(
    within(beta as HTMLElement).getByText('upstream returned 500')
  ).toBeVisible();
  expect(
    within(beta as HTMLElement).getByText('Has failed items')
  ).toBeVisible();
  expect(within(beta as HTMLElement).getByText('0 processing')).toBeVisible();
});

test('filters by search text and by attention state', async () => {
  vi.mocked(getFeeds).mockResolvedValue(feeds);
  const { user } = renderApp('/');

  await user.type(await screen.findByRole('searchbox'), 'beta.example');
  expect(screen.getAllByRole('article')).toHaveLength(1);
  expect(screen.getByRole('link', { name: 'Beta Daily' })).toBeVisible();

  await user.clear(screen.getByRole('searchbox'));
  await user.click(screen.getByRole('button', { name: 'Need attention' }));
  const names = screen
    .getAllByRole('article')
    .map((card) => within(card).getAllByRole('link')[0]?.textContent);
  expect(names).toEqual(['Beta Daily', 'Gamma']);

  await user.type(screen.getByRole('searchbox'), 'nothing matches');
  expect(screen.getByText('No feeds match the current filter.')).toBeVisible();
});

test('shows an empty state that links to feed creation', async () => {
  vi.mocked(getFeeds).mockResolvedValue([]);
  renderApp('/');

  expect(await screen.findByText('No feeds yet')).toBeVisible();
  const links = screen.getAllByRole('link', { name: 'New feed' });
  expect(
    links.every((link) => link.getAttribute('href') === '/feeds/new')
  ).toBe(true);
});

test('reports a load failure and recovers on retry', async () => {
  vi.mocked(getFeeds)
    .mockRejectedValueOnce(new ApiError('internal', 'boom', 500))
    .mockResolvedValue(feeds);
  const { user } = renderApp('/');

  expect(await screen.findByText('A server error occurred.')).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Retry' }));
  expect(await screen.findByRole('link', { name: 'Gamma' })).toBeVisible();
});

test('copies the output feed URL and confirms with a toast', async () => {
  vi.mocked(getFeeds).mockResolvedValue([feeds[0]]);
  const { user } = renderApp('/');

  await user.click(await screen.findByRole('button', { name: 'Copy RSS URL' }));

  expect(await navigator.clipboard.readText()).toBe(
    'http://localhost:5173/feeds/feed-1.xml'
  );
  expect(await screen.findByText('Copied to the clipboard.')).toBeVisible();
});
