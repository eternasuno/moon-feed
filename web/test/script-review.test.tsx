import { fireEvent, screen, within } from '@testing-library/dom';
import { flush } from 'solid-js';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { list } from '../src/api/feeds';
import * as scripts from '../src/api/scripts';
import type { TrialResult } from '../src/api/types';
import { findEditor, replaceCode } from './editor';
import { deferred, makeFeed, makeScriptDetail, trialSuccess } from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail();

const route = `/scripts/${detail.id}`;

const localCode = `-- local draft\n${detail.code}`;

beforeEach(() => {
  vi.mocked(scripts.get).mockResolvedValue(detail);
  vi.mocked(list).mockResolvedValue([makeFeed()]);
});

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

test('clears a persisted local draft when the code matches the saved script', async () => {
  const draftKey = `moonfeed.draft.${detail.id}`;
  renderApp(route);
  const editor = await findEditor();
  replaceCode(editor, localCode);
  flush();
  fireEvent(window, new Event('pagehide'));
  expect(localStorage.getItem(draftKey)).toBe(localCode);

  replaceCode(editor, detail.code);
  flush();
  fireEvent(window, new Event('pagehide'));
  expect(localStorage.getItem(draftKey)).toBeNull();
});

test('a completed trial leaves the newly selected tab open', async () => {
  const run = deferred<TrialResult>();
  vi.mocked(scripts.trial).mockReturnValueOnce(run.promise);
  const { user } = renderApp(route);
  await findEditor();
  await user.click(screen.getByRole('button', { name: 'Trial run' }));
  expect(await screen.findByText('Running trial…')).toBeVisible();
  const settings = screen.getByRole('tab', { name: 'Settings' });
  await user.click(settings);
  run.resolve(trialSuccess);
  const result = await screen.findByText('Trial feed');
  expect(result).not.toBeVisible();
  expect(settings).toHaveAttribute('aria-selected', 'true');
  await user.click(screen.getByRole('tab', { name: 'Preview' }));
  expect(result).toBeVisible();
});

test('keeps a stale trial feed error on the trial result', async () => {
  const run = deferred<TrialResult>();
  const message = 'A trial feed no longer exists';
  vi.mocked(scripts.trial).mockReturnValue(run.promise);
  const { user } = renderApp(route);
  await findEditor();
  await user.click(screen.getByRole('button', { name: 'Trial run' }));
  const picker = screen.getByRole('button', { name: 'Feeds: Example News' });
  await user.click(picker);
  const feed = screen.getByRole('checkbox', { name: 'Example News' });
  expect(feed).toBeChecked();
  await user.click(feed);
  const previewTab = screen.getByRole('tab', { name: 'Preview' });
  await user.click(previewTab);
  run.reject(new ApiError('validation', message, 422, 'feed_ids'));

  expect(
    await screen.findByRole('heading', { name: 'Trial result' })
  ).toBeVisible();
  const panel = screen.getByRole('tabpanel', { name: 'Preview' });
  expect(within(panel).getByRole('alert')).toHaveTextContent(message);
  expect(previewTab).toHaveFocus();
  expect(picker).not.toHaveAttribute('aria-invalid');
  expect(feed).not.toHaveAttribute('aria-invalid');
});

test('shows the unsaved draft notice on Preview and Run history', async () => {
  const { user } = renderApp(route);
  replaceCode(await findEditor(), localCode);
  flush();
  for (const name of ['Run history', 'Preview']) {
    await user.click(screen.getByRole('tab', { name }));
    expect(screen.getByText('Unsaved changes')).toBeVisible();
  }
});
