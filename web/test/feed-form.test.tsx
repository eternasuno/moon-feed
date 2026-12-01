import { screen, waitFor } from '@testing-library/dom';
import { flush } from 'solid-js';
import { expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import {
  createFeed,
  getFeed,
  getFeedItems,
  getUpstreamInfo,
  updateFeed,
} from '../src/api/feeds';
import { makeFeed } from './fixtures';
import { renderApp } from './render';

const source = {
  kind: 'rss_url',
  value: 'https://news.example.org/rss',
} as const;

const channel = {
  title: 'Morning Edition',
  link: 'https://news.example.org/',
  description: 'Daily headlines',
  language: 'en-GB',
  image: 'https://news.example.org/logo.png',
};

const channelFields = [
  ['Title', channel.title],
  ['Channel link', channel.link],
  ['Description', channel.description],
  ['Language', channel.language],
  ['Image URL', channel.image],
] as const;

const name = 'My Morning News';

const feed = makeFeed({
  source,
  channel,
  options: { fetch_interval_min: 25, max_items: 80 },
});

const settingsPath = '/feeds/feed-1/settings';

const enterRequiredFields = async (
  user: ReturnType<typeof renderApp>['user']
) => {
  await user.type(
    await screen.findByLabelText('Upstream RSS URL'),
    source.value
  );
  await user.type(screen.getByLabelText('Name'), name);
};

const stubCreate = () => {
  const created = makeFeed({ id: 'new-feed', name, source, channel });
  vi.mocked(createFeed).mockResolvedValue(created);
  vi.mocked(getFeed).mockResolvedValue(created);
  vi.mocked(getFeedItems).mockResolvedValue([]);
};

test('reads the RSS source, fills the form, and shows a toast', async () => {
  vi.mocked(getUpstreamInfo).mockResolvedValue(channel);
  const { user } = renderApp('/feeds/new');
  await user.type(
    await screen.findByLabelText('Upstream RSS URL'),
    source.value
  );
  expect(screen.getByLabelText('Name')).toHaveValue('');
  await user.click(screen.getByRole('button', { name: 'Read from upstream' }));
  expect(
    await screen.findByText('Channel details read from upstream.')
  ).toBeVisible();
  expect(getUpstreamInfo).toHaveBeenCalledExactlyOnceWith(
    source,
    expect.any(AbortSignal)
  );
  for (const [label, value] of channelFields) {
    expect(screen.getByRole('textbox', { name: label })).toHaveValue(value);
  }

  expect(screen.getByLabelText('Name')).toHaveValue(channel.title);
});

test('preserves a Name already entered by the user', async () => {
  vi.mocked(getUpstreamInfo).mockResolvedValue(channel);
  const { user } = renderApp('/feeds/new');
  await enterRequiredFields(user);
  await user.click(screen.getByRole('button', { name: 'Read from upstream' }));
  expect(
    await screen.findByText('Channel details read from upstream.')
  ).toBeVisible();
  expect(screen.getByLabelText('Title')).toHaveValue(channel.title);
  expect(screen.getByLabelText('Name')).toHaveValue(name);
});

test.each([
  { condition: 'empty', value: '' },
  { condition: 'malformed', value: 'invalid-url' },
])('does not read upstream when the URL is $condition', async ({ value }) => {
  const { user } = renderApp('/feeds/new');
  const url = await screen.findByLabelText('Upstream RSS URL');
  if (value) await user.type(url, value);

  const readButton = screen.getByRole('button', {
    name: 'Read from upstream',
  });
  expect(readButton).toBeEnabled();
  await user.click(readButton);
  flush();

  expect(url).toBeInvalid();
  expect(getUpstreamInfo).toHaveBeenCalledTimes(0);
});

test('shows an upstream read failure as a form alert', async () => {
  vi.mocked(getUpstreamInfo).mockRejectedValue(
    new ApiError('upstream', 'dial tcp: refused', 502)
  );
  const { user } = renderApp('/feeds/new');
  const url = await screen.findByLabelText('Upstream RSS URL');
  await user.type(url, source.value);
  await user.click(screen.getByRole('button', { name: 'Read from upstream' }));

  const alert = await screen.findByRole('alert');
  expect(alert).toHaveTextContent(
    'Could not read the upstream feed. dial tcp: refused'
  );
  expect(url).not.toHaveAttribute('aria-invalid');
  expect(url).toHaveValue(source.value);
  expect(getUpstreamInfo).toHaveBeenCalledTimes(1);
});

test('associates a source validation error with the RSS URL', async () => {
  vi.mocked(getUpstreamInfo).mockRejectedValue(
    new ApiError(
      'validation',
      'must be an absolute http(s) URL',
      400,
      'source.value'
    )
  );
  const { user } = renderApp('/feeds/new');
  const url = await screen.findByLabelText('Upstream RSS URL');
  await user.type(url, source.value);
  await user.click(screen.getByRole('button', { name: 'Read from upstream' }));

  const message =
    'Check the information you entered. must be an absolute http(s) URL';
  await waitFor(() => expect(url).toHaveAttribute('aria-invalid', 'true'));
  expect(url).toHaveAccessibleDescription(message);
});

test('creates a feed with null options for blank settings', async () => {
  stubCreate();
  const { user } = renderApp('/feeds/new');
  await enterRequiredFields(user);
  for (const [label, value] of channelFields) {
    await user.type(screen.getByRole('textbox', { name: label }), value);
  }

  const interval = screen.getByLabelText('Fetch interval');
  expect(interval).toHaveAttribute('placeholder', 'Default 60');
  expect(interval).toHaveValue(null);
  expect(screen.getByLabelText('Items to retain')).toHaveValue(null);
  await user.click(screen.getByRole('button', { name: 'Create feed' }));
  expect(await screen.findByRole('heading', { level: 1, name })).toBeVisible();
  expect(
    await screen.findByText(
      'No items yet. They appear here after the first fetch.'
    )
  ).toBeVisible();
  expect(window.location.pathname).toBe('/feeds/new-feed');
  expect(await screen.findByText('Feed created.')).toBeVisible();
  expect(createFeed).toHaveBeenCalledExactlyOnceWith(
    {
      name,
      source,
      channel,
      options: { fetch_interval_min: null, max_items: null },
    },
    expect.any(AbortSignal)
  );
  expect(getFeed).toHaveBeenCalledWith('new-feed', expect.any(AbortSignal));
  expect(getFeedItems).toHaveBeenCalledWith(
    'new-feed',
    expect.any(AbortSignal)
  );
});

test('sends entered fetch interval and retention as numbers', async () => {
  stubCreate();
  const { user } = renderApp('/feeds/new');
  await enterRequiredFields(user);
  await user.type(screen.getByLabelText('Fetch interval'), '45');
  await user.type(screen.getByLabelText('Items to retain'), '120');
  await user.click(screen.getByRole('button', { name: 'Create feed' }));
  expect(await screen.findByText('Feed created.')).toBeVisible();
  expect(createFeed).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({
      options: { fetch_interval_min: 45, max_items: 120 },
    }),
    expect.any(AbortSignal)
  );
});

test('marks Name invalid and retains values after a Name error', async () => {
  vi.mocked(createFeed).mockRejectedValue(
    new ApiError('validation', 'name required', 400, 'name')
  );
  const { user } = renderApp('/feeds/new');
  await enterRequiredFields(user);
  await user.click(screen.getByRole('button', { name: 'Create feed' }));
  const message = 'Check the information you entered. name required';
  expect(await screen.findByRole('alert')).toHaveTextContent(message);
  const nameField = screen.getByLabelText('Name');
  expect(nameField).toHaveAttribute('aria-invalid', 'true');
  expect(nameField).toHaveAccessibleDescription(message);
  expect(nameField).toHaveValue(name);
  expect(screen.getByLabelText('Upstream RSS URL')).toHaveValue(source.value);
  expect(createFeed).toHaveBeenCalledTimes(1);
});

test('shows a general alert for an unmatched server field', async () => {
  vi.mocked(createFeed).mockRejectedValue(
    new ApiError('validation', 'unsupported source', 400, 'source.kind')
  );
  const { user } = renderApp('/feeds/new');
  await enterRequiredFields(user);
  await user.click(screen.getByRole('button', { name: 'Create feed' }));
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Check the information you entered. unsupported source'
  );
  expect(screen.getByLabelText('Upstream RSS URL')).not.toHaveAttribute(
    'aria-invalid'
  );
  expect(screen.getByLabelText('Name')).not.toHaveAttribute('aria-invalid');
  expect(createFeed).toHaveBeenCalledTimes(1);
});

test('prefills saved fields and updates the heading on rename', async () => {
  vi.mocked(getFeed).mockResolvedValue(feed);
  vi.mocked(updateFeed).mockResolvedValue({ ...feed, name });
  const { user } = renderApp(settingsPath);
  const nameField = await screen.findByLabelText('Name');

  expect(
    screen.getByRole('heading', { level: 1, name: feed.name })
  ).toBeVisible();
  expect(nameField).toHaveValue(feed.name);
  expect(screen.getByLabelText('Upstream RSS URL')).toHaveValue(source.value);
  for (const [label, value] of channelFields) {
    expect(screen.getByRole('textbox', { name: label })).toHaveValue(value);
  }

  expect(screen.getByLabelText('Fetch interval')).toHaveValue(25);
  expect(screen.getByLabelText('Items to retain')).toHaveValue(80);
  await user.clear(nameField);
  await user.type(nameField, name);
  await user.click(screen.getByRole('button', { name: 'Save changes' }));
  expect(await screen.findByRole('heading', { level: 1, name })).toBeVisible();
  expect(await screen.findByText('Feed saved.')).toBeVisible();
  expect(updateFeed).toHaveBeenCalledExactlyOnceWith(
    feed.id,
    { name, source, channel, options: feed.options },
    expect.any(AbortSignal)
  );
});
