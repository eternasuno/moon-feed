import { fireEvent, screen, waitFor, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import * as feeds from '../src/api/feeds';
import * as scripts from '../src/api/scripts';
import { findEditor } from './editor';
import {
  deferred,
  makeFeed,
  makeScriptDetail,
  mockScriptDetail,
} from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail({ status: 'paused', feed_ids: [] });
const button = (name: string) => screen.getByRole('button', { name });
const scheduled = () => screen.getByRole('switch', { name: 'Scheduled runs' });

const backdropClick = (dialog: HTMLElement, start = dialog) => {
  expect(dialog).toHaveAttribute('open');
  fireEvent.pointerDown(start);
  fireEvent.click(dialog);
};

const expectClosed = (dialog: HTMLElement) =>
  waitFor(() => expect(dialog).not.toHaveAttribute('open'));

const openDrawer = async () => {
  mockScriptDetail(detail);
  const { user } = renderApp(`/scripts/${detail.id}`);
  await findEditor();
  await user.click(button('Settings'));
  const drawer = screen.getByRole('dialog', { name: 'Script settings' });
  return { user, drawer };
};

const openDelete = async () => {
  const { user, drawer } = await openDrawer();
  await user.click(
    within(drawer).getByRole('button', { name: 'Delete script' })
  );
  const confirmation = await screen.findByRole('dialog', {
    name: `Delete “${detail.name}”?`,
  });
  return { user, drawer, confirmation };
};

test('closing settings on the backdrop keeps unsaved edits', async () => {
  const { user, drawer } = await openDrawer();
  expect(scheduled()).not.toBeChecked();
  await user.click(scheduled());
  backdropClick(drawer);
  await expectClosed(drawer);
  expect(screen.getByText('Unsaved changes')).toBeVisible();
  await user.click(button('Settings'));
  expect(scheduled()).toBeChecked();
});

test('a drag from inside settings to the backdrop leaves it open', async () => {
  const { drawer } = await openDrawer();
  backdropClick(drawer, scheduled());
  expect(drawer).toHaveAttribute('open');
});

test('the delete backdrop cancels only the script confirmation', async () => {
  const { drawer, confirmation } = await openDelete();
  backdropClick(confirmation);
  await expectClosed(confirmation);
  expect(drawer).toHaveAttribute('open');
  expect(scripts.remove).not.toHaveBeenCalled();
});

test('the confirmation ignores the backdrop during script deletion', async () => {
  const deletion = deferred<void>();
  vi.mocked(scripts.remove).mockReturnValueOnce(deletion.promise);
  const { user, confirmation } = await openDelete();
  await user.click(
    within(confirmation).getByRole('button', { name: 'Delete script' })
  );
  expect(scripts.remove).toHaveBeenCalledTimes(1);
  expect(confirmation).toHaveAttribute('aria-busy', 'true');
  backdropClick(confirmation);
  expect(confirmation).toHaveAttribute('open');
  deletion.resolve();
  await expectClosed(confirmation);
});

test('the backdrop cancels feed deletion', async () => {
  vi.mocked(feeds.list).mockResolvedValue([makeFeed()]);
  const { user } = renderApp('/feeds');
  await user.click(
    await screen.findByRole('button', { name: 'Delete Example News' })
  );
  const confirmation = await screen.findByRole('dialog', {
    name: 'Delete “Example News”?',
  });
  backdropClick(confirmation);
  await expectClosed(confirmation);
  expect(feeds.remove).not.toHaveBeenCalled();
});

test('the backdrop closes script documentation', async () => {
  mockScriptDetail(detail);
  vi.mocked(scripts.getScriptDocs).mockResolvedValue('# Lua API');
  const { user } = renderApp(`/scripts/${detail.id}`);
  const name = 'Script documentation';
  await user.click(await screen.findByRole('button', { name }));
  const dialog = await screen.findByRole('dialog', { name });
  backdropClick(dialog);
  await expectClosed(dialog);
});

test.each([
  ['/feeds', 'Add feed', 'Add feed', 'Name (optional)'],
  ['/feeds', 'Edit Example News', 'Edit feed', 'Name (optional)'],
  ['/tokens', 'Create token', 'Create token', 'Name'],
])(
  '%s %s keeps input on backdrop click until Cancel',
  async (path, action, name, label) => {
    vi.mocked(feeds.list).mockResolvedValue([makeFeed()]);
    const { user } = renderApp(path);
    const opener =
      path === '/tokens'
        ? await screen.findByText(action, { selector: 'header button' })
        : await screen.findByRole('button', { name: action });
    await user.click(opener);
    const dialog = await screen.findByRole('dialog', { name });
    const editor = within(dialog);
    const input = editor.getByRole('textbox', { name: label });
    await user.clear(input);
    await user.type(input, 'Reader');
    backdropClick(dialog);
    expect(dialog).toHaveAttribute('open');
    expect(input).toHaveValue('Reader');
    await user.click(editor.getByRole('button', { name: 'Cancel' }));
    await expectClosed(dialog);
  }
);
