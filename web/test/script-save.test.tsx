import { screen } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { list } from '../src/api/feeds';
import * as scripts from '../src/api/scripts';
import { findEditor, replaceCode } from './editor';
import { makeFeed, makeScriptDetail, mockScriptDetail } from './fixtures';
import { renderApp } from './render';

type User = ReturnType<typeof renderApp>['user'];

const overrideGlobalInterval = async (user: User, value: string) => {
  const interval = screen.getByRole('spinbutton', { name: 'Run interval' });
  expect(interval).toBeDisabled();
  expect(interval).toHaveValue(60);
  const name = 'Use global default for Run interval';
  await user.click(screen.getByRole('switch', { name }));
  expect(interval).toHaveValue(60);
  await user.clear(interval);
  await user.type(interval, value);
};

const payload = {
  name: 'Evening news',
  code: '-- edited\nreturn { items = {} }',
  timeout_sec: null,
  memory_mib: null,
  cache_mib: null,
  auth_required: false,
  status: 'active',
  feed_ids: ['feed-1'],
};

test.each([
  ['the current settings', 30],
  ['all limits inherited', null],
  ['a custom interval equal to the global default', 60],
])('saves a renamed script with %s in place', async (_, interval) => {
  const detail = makeScriptDetail({ interval_min: null, feed_ids: [] });
  mockScriptDetail(detail);
  vi.mocked(list).mockResolvedValue([makeFeed()]);
  const route = `/scripts/${detail.id}`;
  const { user } = renderApp(route);
  const editor = await findEditor();
  replaceCode(editor, payload.code);
  const name = screen.getByRole('textbox', { name: 'Script name' });
  await user.clear(name);
  await user.type(name, 'Evening news');
  await user.click(
    screen.getByRole('button', { name: 'Feeds: No feeds selected' })
  );
  await user.click(screen.getByRole('checkbox', { name: 'Example News' }));
  await user.click(screen.getByRole('button', { name: 'Settings' }));
  if (interval !== null) {
    await overrideGlobalInterval(user, String(interval));
  }

  await user.click(screen.getByRole('button', { name: 'Done' }));
  await user.click(screen.getByRole('button', { name: 'Save' }));
  expect(await screen.findByText('Script saved.')).toBeVisible();
  expect(name).toHaveValue('Evening news');
  expect(window.location.pathname).toBe(route);
  expect(await findEditor()).toBe(editor);

  expect(scripts.update).toHaveBeenCalledExactlyOnceWith(
    detail.id,
    { ...payload, interval_min: interval },
    expect.any(AbortSignal)
  );
  expect(scripts.get).toHaveBeenCalledExactlyOnceWith(
    detail.id,
    expect.any(AbortSignal)
  );
  expect(localStorage.getItem(`moonfeed.draft.${detail.id}`)).toBeNull();
});
