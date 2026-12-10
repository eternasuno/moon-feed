import { screen } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { list } from '../src/api/feeds';
import * as scripts from '../src/api/scripts';
import { findEditor } from './editor';
import { makeFeed, makeScriptDetail, mockScriptDetail } from './fixtures';
import { renderApp } from './render';

const firstFeed = makeFeed();

const secondFeed = makeFeed({ id: 'feed-2', name: 'Other News' });

const unselectedFeed = makeFeed({ id: 'feed-3', name: 'Extra News' });

const copiedValues = {
  code: '-- Copied headlines\nreturn { items = {} }',
  feed_ids: [firstFeed.id, secondFeed.id],
  interval_min: 45,
  timeout_sec: 90,
  memory_mib: 64,
  cache_mib: 25,
  auth_required: true,
};

const source = makeScriptDetail({ ...copiedValues, id: 'duplicate/source' });

const route = `/scripts/new?from=${encodeURIComponent(source.id)}`;

const draftKey = 'moonfeed.draft.new';

const expectCopiedSettings = () => {
  for (const feed of [firstFeed, secondFeed]) {
    expect(screen.getByRole('checkbox', { name: feed.name })).toBeChecked();
  }

  expect(
    screen.getByRole('checkbox', { name: unselectedFeed.name })
  ).not.toBeChecked();
  for (const [name, value] of [
    ['Run interval', copiedValues.interval_min],
    ['Run timeout', copiedValues.timeout_sec],
    ['Memory limit', copiedValues.memory_mib],
    ['Cache limit', copiedValues.cache_mib],
  ] as const) {
    const input = screen.getByRole('spinbutton', { name });
    expect(input).toBeEnabled();
    expect(input).toHaveValue(value);
    expect(
      screen.getByRole('switch', { name: `Use global default for ${name}` })
    ).not.toBeChecked();
  }

  expect(
    screen.getByRole('switch', { name: 'Output requires authentication' })
  ).toHaveAttribute('aria-checked', 'true');
};

test('prefills a duplicate and creates a new script only on save', async () => {
  const payload = { ...copiedValues, name: 'Evening headlines' };
  const created = makeScriptDetail({ ...payload, id: 'created-duplicate' });
  mockScriptDetail(source);
  vi.mocked(scripts.create).mockResolvedValue(created);
  vi.mocked(list).mockResolvedValue([firstFeed, secondFeed, unselectedFeed]);
  const { user } = renderApp(route);

  expect((await findEditor()).state.doc.toString()).toBe(source.code);
  expect(scripts.get).toHaveBeenCalledExactlyOnceWith(
    source.id,
    expect.any(AbortSignal)
  );
  expect(screen.getByRole('heading', { name: 'New script' })).toBeVisible();
  expect(await screen.findByText('Unsaved draft')).toBeVisible();
  await user.click(screen.getByRole('tab', { name: 'Settings' }));
  const name = screen.getByRole('textbox', { name: 'Script name' });
  expect(name).toHaveValue('');
  expectCopiedSettings();

  await user.type(name, payload.name);
  expect(scripts.create).not.toHaveBeenCalled();
  vi.mocked(scripts.get).mockResolvedValue(created);
  await user.click(screen.getByRole('button', { name: 'Save' }));

  expect(
    await screen.findByRole('heading', { name: created.name })
  ).toBeVisible();
  expect(scripts.create).toHaveBeenCalledExactlyOnceWith(
    payload,
    expect.any(AbortSignal)
  );
  expect(scripts.update).not.toHaveBeenCalled();
  expect(window.location.pathname).toBe(`/scripts/${created.id}`);
});

test('replaces a stored new-script draft with the copied code', async () => {
  localStorage.setItem(draftKey, '-- Previously stored draft');
  mockScriptDetail(source);
  renderApp(route);

  expect((await findEditor()).state.doc.toString()).toBe(source.code);
  expect(localStorage.getItem(draftKey)).toBe(source.code);
  expect(await screen.findByText('Unsaved draft')).toBeVisible();
});

test('shows a load error and retry action when the source is missing', async () => {
  vi.mocked(scripts.get).mockRejectedValue(
    new ApiError('not_found', 'Script not found', 404)
  );
  renderApp(route);

  expect(await screen.findByRole('alert')).toHaveTextContent(
    'The requested resource was not found.'
  );
  expect(screen.getByRole('button', { name: 'Retry' })).toBeVisible();
});
