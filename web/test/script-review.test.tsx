import { EditorView } from '@codemirror/view';
import { fireEvent, screen, within } from '@testing-library/dom';
import { flush } from 'solid-js';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { list } from '../src/api/feeds';
import * as scripts from '../src/api/scripts';
import type { TrialResult } from '../src/api/types';
import { deferred, makeFeed, makeScriptDetail } from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail();

const route = `/scripts/${detail.id}`;

const draftKey = `moonfeed.draft.${detail.id}`;

const remoteCode = `-- saved in another tab\n${detail.code}`;

const localCode = `-- local draft\n${detail.code}`;

beforeEach(() => {
  vi.mocked(scripts.get).mockResolvedValue(detail);
  vi.mocked(list).mockResolvedValue([makeFeed()]);
});

const findEditor = async () => {
  const content = await screen.findByLabelText('Lua script');
  const view = EditorView.findFromDOM(content);
  if (!view) throw new Error('Could not find the Lua CodeMirror editor');

  return view;
};

const replaceCode = (editor: EditorView, code: string) => {
  editor.dispatch({
    changes: { from: 0, to: editor.state.doc.length, insert: code },
  });
  flush();
};

test('ignores a submit from a form inside the editor', async () => {
  renderApp(route);
  const editor = await findEditor();
  const searchForm = document.createElement('form');
  editor.dom.append(searchForm);
  try {
    expect(fireEvent.submit(searchForm)).toBe(true);
    expect(scripts.update).not.toHaveBeenCalled();
  } finally {
    searchForm.remove();
  }
});

test('loads remotely saved code on pause when the editor is clean', async () => {
  vi.mocked(scripts.update).mockResolvedValue({
    ...detail,
    status: 'paused',
    code: remoteCode,
  });
  const { user } = renderApp(route);
  const editor = await findEditor();
  await user.click(screen.getByRole('button', { name: 'Pause script' }));
  await screen.findByRole('button', { name: 'Resume script' });

  expect(editor.state.doc.toString()).toBe(remoteCode);
  expect(screen.queryByText('Unsaved draft')).not.toBeInTheDocument();
});

test('keeps a local draft on resume and clears it when it matches the newly saved code', async () => {
  vi.mocked(scripts.get).mockResolvedValue({ ...detail, status: 'paused' });
  vi.mocked(scripts.update).mockResolvedValue({ ...detail, code: remoteCode });
  const { user } = renderApp(route);
  const editor = await findEditor();
  replaceCode(editor, localCode);
  await user.click(screen.getByRole('button', { name: 'Resume script' }));
  await screen.findByRole('button', { name: 'Pause script' });
  fireEvent(window, new Event('pagehide'));
  expect(editor.state.doc.toString()).toBe(localCode);
  expect(localStorage.getItem(draftKey)).toBe(localCode);

  replaceCode(editor, remoteCode);
  fireEvent(window, new Event('pagehide'));
  expect(localStorage.getItem(draftKey)).toBeNull();
  expect(screen.queryByText('Unsaved draft')).not.toBeInTheDocument();
});

test('keeps a stale trial feed error on the trial result', async () => {
  const run = deferred<TrialResult>();
  const message = 'A trial feed no longer exists';
  vi.mocked(scripts.trial).mockReturnValue(run.promise);
  const { user } = renderApp(route);
  await findEditor();
  await user.click(screen.getByRole('button', { name: 'Trial run' }));
  await user.click(screen.getByRole('tab', { name: 'Settings' }));
  const feed = screen.getByRole('checkbox', { name: 'Example News' });
  expect(feed).toBeChecked();
  await user.click(feed);
  const codeTab = screen.getByRole('tab', { name: 'Code' });
  await user.click(codeTab);
  run.reject(new ApiError('validation', message, 422, 'feed_ids'));

  expect(
    await screen.findByRole('heading', { name: 'Trial result' })
  ).toBeVisible();
  const panel = screen.getByRole('tabpanel', { name: 'Code' });
  expect(within(panel).getByRole('alert')).toHaveTextContent(message);
  expect(codeTab).toHaveFocus();
  expect(feed).not.toHaveAttribute('aria-invalid');
});

test('shows the unsaved draft notice on Settings and History', async () => {
  const { user } = renderApp(route);
  replaceCode(await findEditor(), localCode);
  for (const name of ['Settings', 'Run history']) {
    await user.click(screen.getByRole('tab', { name }));
    expect(screen.getByText('Unsaved draft')).toBeVisible();
  }
});
