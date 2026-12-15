import { screen } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { list } from '../src/api/feeds';
import { update } from '../src/api/scripts';
import { findEditor } from './editor';
import { makeFeed, makeScriptDetail, mockScriptDetail } from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail({ feed_ids: [] });
const feeds = ['Arts', 'Books', 'Culture'].map((name, index) =>
  makeFeed({ name, id: `feed-${index + 1}` })
);
const picker = () => screen.getByRole('button', { name: /^Feeds:/ });
const checkbox = (name: string) => screen.getByRole('checkbox', { name });
const save = () => screen.getByRole('button', { name: 'Save' });

beforeEach(() => {
  mockScriptDetail(detail);
  vi.mocked(list).mockResolvedValue(feeds);
});

const open = async () => {
  const { user } = renderApp(`/scripts/${detail.id}`);
  await findEditor();
  await user.click(picker());
  const search = screen.getByRole('searchbox', { name: 'Search feeds' });
  expect(search).toHaveFocus();
  return { user, search };
};

test('shows names for one or two selections and a count for three', async () => {
  const { user } = await open();
  expect(picker()).toHaveTextContent('No feeds selected');
  await user.click(checkbox('Arts'));
  expect(picker()).toHaveTextContent(/^Arts$/);
  await user.click(checkbox('Books'));
  expect(picker()).toHaveTextContent('Arts, Books');
  await user.click(checkbox('Culture'));
  expect(picker()).toHaveTextContent('3 feeds');
  expect(screen.getByRole('link', { name: 'Manage feeds' })).toHaveAttribute(
    'href',
    '/feeds'
  );
});

test('search is clean and hidden choices stay checked and submitted', async () => {
  mockScriptDetail({ ...detail, feed_ids: ['feed-1'] });
  const { user, search } = await open();
  expect(checkbox('Arts')).toBeChecked();
  await user.type(search, 'book');
  expect(screen.queryByRole('checkbox', { name: 'Arts' })).toBeNull();
  expect(screen.queryByText('Unsaved changes')).toBeNull();
  await user.click(checkbox('Books'));
  expect(screen.getByText('Unsaved changes')).toBeVisible();
  await user.clear(search);
  expect(checkbox('Arts')).toBeChecked();
  await user.type(search, 'book');
  await user.click(save());
  await screen.findByText('Script saved.');
  expect(vi.mocked(update).mock.calls[0]?.[1].feed_ids).toEqual([
    'feed-1',
    'feed-2',
  ]);
});

test('a feed_ids error opens the picker and focuses the first checkbox', async () => {
  vi.mocked(update).mockRejectedValueOnce(
    new ApiError('validation', 'Choose a feed', 422, 'feed_ids')
  );
  const { user } = renderApp(`/scripts/${detail.id}`);
  await findEditor();
  await user.click(save());
  expect(await screen.findByRole('alert')).toHaveTextContent('Choose a feed');
  expect(checkbox('Arts').closest('[popover]')?.matches(':popover-open')).toBe(
    true
  );
  expect(checkbox('Arts')).toHaveFocus();
});
