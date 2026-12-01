import { EditorView } from '@codemirror/view';
import { fireEvent, screen, waitFor, within } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { getFeed } from '../src/api/feeds';
import {
  getProcessor,
  getScriptDocs,
  getTrialSamples,
  runTrial,
  saveProcessor,
} from '../src/api/script';
import { baseOutcome, makeFeed, makeItem } from './fixtures';
import { cleanupApp, renderApp } from './render';

const scriptPage = '/feeds/feed-1/script';

const feedId = 'feed-1';

const savedCode = 'return item';

const markdown = '# Docs\n\nUse `ctx.log`.';

beforeEach(() => {
  vi.mocked(getFeed).mockResolvedValue(makeFeed());
  vi.mocked(getProcessor).mockResolvedValue({ code: savedCode });
  vi.mocked(saveProcessor).mockImplementation(async (_feedId, code) => ({
    code,
  }));
  vi.mocked(getScriptDocs).mockResolvedValue(markdown);
});

const findEditor = async () => {
  const content = await screen.findByLabelText('Lua script');
  const editor = content.closest<HTMLElement>('.cm-editor');
  const view = editor && EditorView.findFromDOM(editor);
  if (!view) throw new Error('Could not find the Lua CodeMirror editor');

  return view;
};

test('opens the editor with the saved script and status', async () => {
  renderApp(scriptPage);

  const view = await findEditor();
  expect(view.contentDOM).toHaveTextContent(savedCode);
  expect(await screen.findByText('Matches the saved script')).toBeVisible();
});

const replaceCode = (view: EditorView, code: string) => {
  view.dispatch({
    changes: { from: 0, to: view.state.doc.length, insert: code },
  });
};

const expectSave = (code: string) => {
  expect(saveProcessor).toHaveBeenCalledExactlyOnceWith(
    feedId,
    code,
    expect.any(AbortSignal)
  );
};

test('restores the saved script when discarding a draft', async () => {
  const draftKey = 'moonfeed.draft.feed-1';
  const draft = 'return nil';
  localStorage.setItem(draftKey, draft);
  const { user } = renderApp(scriptPage);

  const view = await findEditor();
  expect(view.contentDOM).toHaveTextContent(draft);
  expect(await screen.findByText('Unsaved draft')).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Discard draft' }));

  expect(await screen.findByText('Matches the saved script')).toBeVisible();
  expect(view.contentDOM).toHaveTextContent(savedCode);
  expect(localStorage.getItem(draftKey)).toBeNull();
  expect(saveProcessor).toHaveBeenCalledTimes(0);
});

test('marks edits unsaved and saves them from the toolbar', async () => {
  const { user } = renderApp(scriptPage);
  const code = 'return nil';
  replaceCode(await findEditor(), code);

  expect(await screen.findByText('Unsaved draft')).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Save' }));

  expect(await screen.findByText('Script saved.')).toBeVisible();
  expectSave(code);
  expect(await screen.findByText('Matches the saved script')).toBeVisible();
});

test('requires confirmation before clearing the saved script', async () => {
  const { user } = renderApp(scriptPage);
  replaceCode(await findEditor(), '');
  expect(await screen.findByText('Unsaved draft')).toBeVisible();
  const save = screen.getByRole('button', { name: 'Save' });
  const dialogName = { name: 'Clear the script?' };

  await user.click(save);
  const dialog = await screen.findByRole('dialog', dialogName);
  expect(dialog).toBeVisible();
  expect(saveProcessor).toHaveBeenCalledTimes(0);

  await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
  await waitFor(() => {
    expect(screen.queryByRole('dialog', dialogName)).not.toBeInTheDocument();
  });
  expect(saveProcessor).toHaveBeenCalledTimes(0);
  expect(screen.getByText('Unsaved draft')).toBeVisible();

  await user.click(save);
  const reopened = await screen.findByRole('dialog', dialogName);
  await user.click(
    within(reopened).getByRole('button', { name: 'Clear script' })
  );

  expect(await screen.findByText('Script saved.')).toBeVisible();
  expectSave('');
});

test('reports a script error and highlights the failing line', async () => {
  const message = 'script:2: syntax error near x';
  vi.mocked(saveProcessor).mockRejectedValue(
    new ApiError('script', message, 422)
  );
  const { user } = renderApp(scriptPage);
  const view = await findEditor();
  const code = 'local item = {}\nx';
  replaceCode(view, code);
  await user.click(screen.getByRole('button', { name: 'Save' }));

  expect(await screen.findByRole('alert')).toHaveTextContent(
    `The script failed. ${message}`
  );
  expectSave(code);
  const lines = view.contentDOM.querySelectorAll('.cm-line');
  expect(lines).toHaveLength(2);
  expect(lines[1]).toHaveClass('bg-error/20!');
  expect(lines[0]).not.toHaveClass('bg-error/20!');
});

test('saves from Ctrl+S inside the editor', async () => {
  renderApp(scriptPage);
  const view = await findEditor();
  const code = 'return nil';
  replaceCode(view, code);
  view.contentDOM.focus();

  fireEvent.keyDown(view.contentDOM, { key: 's', ctrlKey: true });

  expect(await screen.findByText('Script saved.')).toBeVisible();
  expectSave(code);
});

test('renders the Markdown docs and copies their raw text', async () => {
  const { user } = renderApp(scriptPage);

  expect(
    await screen.findByRole('heading', { name: 'Docs', level: 1 })
  ).toBeVisible();
  expect(screen.getByText('ctx.log', { selector: 'code' })).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Copy for your LLM' }));

  expect(await navigator.clipboard.readText()).toBe(markdown);
});

const findSample = async (name: string) => {
  const heading = await screen.findByRole('heading', { name });
  const card = heading.closest('article');
  if (!card) throw new Error(`Could not find the card for ${name}`);

  return within(card);
};

const sampleItems = [1, 2, 3].map((number) =>
  makeItem({ title: `Upstream item ${number}`, content: '' })
);

const mappedOutcome = {
  ...baseOutcome,
  output: makeItem({ title: 'Updated title', content: '' }),
  logs: ['mapped item'],
};

test('runs the edited script on each sample and shows outcomes', async () => {
  vi.mocked(getTrialSamples).mockResolvedValue({ items: sampleItems });
  vi.mocked(runTrial)
    .mockResolvedValueOnce(mappedOutcome)
    .mockResolvedValueOnce({ ...baseOutcome, status: 'filtered' })
    .mockRejectedValueOnce(
      new ApiError('internal', 'unexpected run failure', 500)
    );
  const { user } = renderApp(scriptPage);
  const code = '-- trial edit\nreturn item';
  replaceCode(await findEditor(), code);

  await user.click(screen.getByRole('button', { name: 'Trial run' }));

  const processed = await findSample('Sample 1');
  expect(processed.getByText('Processed')).toBeVisible();
  expect(
    processed.getByText('Updated title').closest('section')
  ).toContainElement(processed.getByRole('heading', { name: 'After' }));
  expect(processed.getByRole('heading', { name: 'Logs' })).toBeVisible();
  expect(processed.getByText('mapped item')).toBeVisible();
  expect((await findSample('Sample 2')).getByText('Filtered')).toBeVisible();
  const failed = await findSample('Sample 3');
  expect(failed.getByText('Failed')).toBeVisible();
  expect(failed.getByText('A server error occurred.')).toBeVisible();
  await screen.findByRole('button', { name: 'Trial run' });
  expect(screen.getAllByRole('heading', { name: /^Sample / })).toHaveLength(3);
  expect(getTrialSamples).toHaveBeenCalledExactlyOnceWith(
    feedId,
    expect.any(AbortSignal)
  );
  expect(runTrial).toHaveBeenCalledTimes(3);
  for (const [index, item] of sampleItems.entries()) {
    const args = [feedId, code, item, expect.any(AbortSignal)];
    expect(runTrial).toHaveBeenNthCalledWith(index + 1, ...args);
  }

  expect(saveProcessor).toHaveBeenCalledTimes(0);
});

test('previews before and after content in sandboxed frames', async () => {
  const before = '<p>Original body</p>';
  const after = '<p>Rewritten body</p>';
  vi.mocked(getTrialSamples).mockResolvedValue({
    items: [makeItem({ content: before })],
  });
  vi.mocked(runTrial).mockResolvedValue({
    ...baseOutcome,
    output: makeItem({ content: after }),
  });
  const { user } = renderApp(scriptPage);
  await findEditor();

  await user.click(screen.getByRole('button', { name: 'Trial run' }));

  const sample = await findSample('Sample 1');
  const frames = [
    sample.getByTitle('Content preview before processing'),
    sample.getByTitle('Content preview after processing'),
  ];
  expect(frames.map((frame) => frame.getAttribute('srcdoc'))).toEqual([
    before,
    after,
  ]);
  for (const frame of frames) {
    expect(frame).toHaveAttribute('sandbox', '');
  }
});

test('autosaves an edit as a draft that returns after reopening', async () => {
  const draft = '-- unsaved edit\nreturn item';
  renderApp(scriptPage);
  const editor = await findEditor();

  vi.useFakeTimers();
  try {
    replaceCode(editor, draft);
    vi.advanceTimersByTime(350);
    expect(localStorage.getItem('moonfeed.draft.feed-1')).toBe(draft);
  } finally {
    vi.useRealTimers();
  }

  cleanupApp();

  renderApp(scriptPage);

  const view = await findEditor();
  await waitFor(() => expect(view.state.doc.toString()).toBe(draft));
  expect(await screen.findByText('Unsaved draft')).toBeVisible();
});

test('reports a sample request failure without running a trial', async () => {
  vi.mocked(getTrialSamples).mockRejectedValue(
    new ApiError('internal', 'sample failure', 500)
  );
  const { user } = renderApp(scriptPage);
  await findEditor();

  await user.click(screen.getByRole('button', { name: 'Trial run' }));

  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Could not fetch trial samples. A server error occurred.'
  );
  expect(getTrialSamples).toHaveBeenCalledExactlyOnceWith(
    feedId,
    expect.any(AbortSignal)
  );
  expect(runTrial).toHaveBeenCalledTimes(0);
});

test('reports an empty upstream feed without running a trial', async () => {
  vi.mocked(getTrialSamples).mockResolvedValue({ items: [] });
  const { user } = renderApp(scriptPage);
  await findEditor();

  await user.click(screen.getByRole('button', { name: 'Trial run' }));

  expect(
    await screen.findByText('The upstream feed has no items to try.')
  ).toBeVisible();
  expect(getTrialSamples).toHaveBeenCalledExactlyOnceWith(
    feedId,
    expect.any(AbortSignal)
  );
  expect(runTrial).toHaveBeenCalledTimes(0);
});
