import { screen, waitFor, within } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError, logout } from '../src/api/client';
import * as scripts from '../src/api/scripts';
import { findEditor, replaceCode } from './editor';
import { makeScriptDetail, mockScriptDetail } from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail({ feed_ids: [] });
const route = `/scripts/${detail.id}`;
const key = `moonfeed.draft.${detail.id}`;
const draft = `-- draft\n${detail.code}`;
const dirty = () => screen.queryByText('Unsaved changes');
const button = (name: string) => screen.getByRole('button', { name });
const nameInput = () => screen.getByRole('textbox', { name: 'Script name' });
const back = () => screen.getByRole('link', { name: 'Back to Home' });
const prompt = () =>
  screen.getByRole('dialog', { name: 'Leave without saving?' });

beforeEach(() => mockScriptDetail(detail));

const open = async () => {
  const { user } = renderApp(route);
  const editor = await findEditor();
  return { user, editor };
};

test('a name edit stays dirty after restoring the original name', async () => {
  const { user } = await open();
  expect(dirty()).toBeNull();
  await user.type(nameInput(), 'x');
  expect(dirty()).toBeVisible();
  await user.keyboard('{Backspace}');
  expect(nameInput()).toHaveValue(detail.name);
  expect(dirty()).toBeVisible();
});

test('switching to a global default marks the script dirty', async () => {
  const { user } = await open();
  await user.click(screen.getByRole('tab', { name: 'Settings' }));
  expect(dirty()).toBeNull();
  const name = 'Use global default for Run interval';
  await user.click(screen.getByRole('switch', { name }));
  await user.click(screen.getByRole('tab', { name: 'Preview' }));
  expect(dirty()).toBeVisible();
});

test('cache search keeps the script clean', async () => {
  vi.mocked(scripts.listCache).mockResolvedValue({
    entries: [],
    total_bytes: 0,
    total_count: 0,
    next_after: null,
  });
  const { user } = await open();
  await user.click(screen.getByRole('tab', { name: 'Cache' }));
  const search = await screen.findByRole('textbox', { name: 'Key prefix' });
  await user.type(search, 'news');
  expect(search).toHaveValue('news');
  expect(dirty()).toBeNull();
});

test('a draft equal to saved code is removed before editing', async () => {
  localStorage.setItem(key, detail.code);
  const { editor } = await open();
  expect(editor.state.doc.toString()).toBe(detail.code);
  expect(localStorage.getItem(key)).toBeNull();
  expect(dirty()).toBeNull();
});

test('only a successful save clears a code edit and keeps the editor mounted', async () => {
  vi.mocked(scripts.update).mockRejectedValueOnce(
    new ApiError('validation', 'Bad code', 422, 'code')
  );
  const { user, editor } = await open();
  const node = editor.contentDOM;
  expect(dirty()).toBeNull();
  replaceCode(editor, draft);
  await screen.findByText('Unsaved changes');
  await user.click(button('Save'));
  expect(await screen.findByRole('alert')).toHaveTextContent('Bad code');
  expect(dirty()).toBeVisible();
  await user.click(button('Save'));
  await screen.findByText('Script saved.');
  expect(dirty()).toBeNull();
  expect(screen.getByLabelText('Lua script')).toBe(node);
  expect(screen.queryByText('Loading…')).toBeNull();
  expect(scripts.get).toHaveBeenCalledTimes(1);
  expect(window.location.pathname).toBe(route);
});

test('Stay keeps restored code and current edits, Leave goes home and discards the draft', async () => {
  localStorage.setItem(key, draft);
  const { user, editor } = await open();
  expect(editor.state.doc.toString()).toBe(draft);
  expect(dirty()).toBeVisible();
  await user.type(nameInput(), ' edited');
  await user.click(back());
  const dialog = prompt();
  expect(dialog).toHaveAttribute('open');
  expect(button('Stay')).toHaveFocus();
  await user.click(button('Stay'));
  expect(dialog).not.toHaveAttribute('open');
  expect(window.location.pathname).toBe(route);
  expect(nameInput()).toHaveValue(`${detail.name} edited`);
  expect(editor.state.doc.toString()).toBe(draft);
  expect(localStorage.getItem(key)).toBe(draft);
  replaceCode(editor, '-- newer');
  await user.click(back());
  await user.click(button('Leave'));
  await waitFor(() => expect(window.location.pathname).toBe('/'));
  expect(editor.contentDOM).not.toBeInTheDocument();
  expect(localStorage.getItem(key)).toBeNull();
});

test('a clean script goes straight home', async () => {
  const { user } = await open();
  await user.click(back());
  await waitFor(() => expect(window.location.pathname).toBe('/'));
  expect(screen.queryByText('Leave without saving?')).toBeNull();
});

test('deleting a dirty script discards its draft and goes straight home', async () => {
  localStorage.setItem(key, draft);
  const { user } = await open();
  expect(dirty()).toBeVisible();
  await user.click(screen.getByRole('tab', { name: 'Settings' }));
  const panel = screen.getByRole('tabpanel', { name: 'Settings' });
  const name = 'Delete script';
  await user.click(within(panel).getByRole('button', { name }));
  const dialog = screen.getByRole('dialog', {
    name: `Delete “${detail.name}”?`,
  });
  await user.click(within(dialog).getByRole('button', { name }));
  await screen.findByText('Script deleted.');
  await waitFor(() => expect(window.location.pathname).toBe('/'));
  expect(scripts.remove).toHaveBeenCalledTimes(1);
  expect(localStorage.getItem(key)).toBeNull();
  expect(screen.queryByText('Leave without saving?')).toBeNull();
});

test('logout waits for Leave before signing out once', async () => {
  const { user } = await open();
  await user.type(nameInput(), ' edited');
  await user.click(button('Preferences'));
  await user.click(button('Log out'));
  expect(prompt()).toHaveAttribute('open');
  expect(logout).not.toHaveBeenCalled();
  await user.click(button('Leave'));
  await waitFor(() => expect(window.location.pathname).toBe('/login'));
  expect(logout).toHaveBeenCalledTimes(1);
});
