import { EditorView } from '@codemirror/view';
import { fireEvent, screen, waitFor, within } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import * as scripts from '../src/api/scripts';
import { list } from '../src/api/subscriptions';
import type { TrialResult } from '../src/api/types';
import { deferred, makeScriptDetail, makeSubscription, now } from './fixtures';
import { cleanupApp, renderApp } from './render';

const detail = makeScriptDetail();
const route = `/scripts/${detail.id}`;
const draftKey = `moonfeed.draft.${detail.id}`;
const changedCode = '-- edited\nreturn { items = {} }';
const secondSubscription = makeSubscription({
  id: 'subscription-2',
  name: 'Other News',
});

beforeEach(() => {
  vi.mocked(scripts.get).mockResolvedValue(detail);
  vi.mocked(list).mockResolvedValue([makeSubscription(), secondSubscription]);
  vi.mocked(scripts.update).mockImplementation(async (_id, patch) => ({
    ...detail,
    ...patch,
  }));
});

const findEditor = async () => {
  const content = await screen.findByLabelText('Lua script');
  const editor = content.closest<HTMLElement>('.cm-editor');
  const view = editor && EditorView.findFromDOM(editor);
  if (!view) throw new Error('Could not find the Lua CodeMirror editor');

  return view;
};

const replaceCode = (editor: EditorView, code: string) => {
  editor.dispatch({
    changes: { from: 0, to: editor.state.doc.length, insert: code },
  });
};

const saveButton = () => screen.getByRole('button', { name: 'Save' });

const expectLineTwoMarked = (editor: EditorView) => {
  const lines = editor.contentDOM.querySelectorAll('.cm-line');
  expect(lines).toHaveLength(2);
  expect(lines[0]).not.toHaveClass('bg-error/20!');
  expect(lines[1]).toHaveClass('bg-error/20!');
};

test('creates a script with the current settings and opens its detail route', async () => {
  const created = makeScriptDetail({
    name: 'Evening news',
    code: changedCode,
    interval_min: 30,
  });
  vi.mocked(scripts.create).mockResolvedValue(created);
  vi.mocked(scripts.get).mockResolvedValue(created);
  const { user } = renderApp('/scripts/new');
  replaceCode(await findEditor(), changedCode);
  await user.type(
    screen.getByRole('textbox', { name: 'Script name' }),
    created.name
  );
  await user.type(
    screen.getByRole('spinbutton', { name: 'Run interval' }),
    '30'
  );
  await user.click(screen.getByRole('checkbox', { name: 'Example News' }));
  await user.click(saveButton());

  expect(
    await screen.findByRole('heading', { name: created.name })
  ).toBeVisible();
  expect(window.location.pathname).toBe(route);
  expect(scripts.create).toHaveBeenCalledExactlyOnceWith(
    {
      name: created.name,
      code: changedCode,
      interval_min: 30,
      subscription_ids: ['subscription-1'],
    },
    expect.any(AbortSignal)
  );
  expect(scripts.get).toHaveBeenCalledExactlyOnceWith(
    created.id,
    expect.any(AbortSignal)
  );
  expect(localStorage.getItem('moonfeed.draft.new')).toBeNull();
});

test.each(['button', 'Ctrl+S'])(
  'saves an existing draft via %s',
  async (method) => {
    const { user } = renderApp(route);
    const editor = await findEditor();
    expect(screen.getByRole('heading', { name: detail.name })).toBeVisible();
    expect(screen.getByText('scheduled run finished')).toBeVisible();
    expect(
      screen.getByRole('checkbox', { name: 'Example News' })
    ).toBeChecked();
    replaceCode(editor, changedCode);
    expect(await screen.findByText('Unsaved draft')).toBeVisible();
    if (method === 'button') {
      await user.click(saveButton());
    } else {
      fireEvent.keyDown(editor.contentDOM, { key: 's', ctrlKey: true });
    }

    expect(await screen.findByText('Script saved.')).toBeVisible();
    expect(scripts.update).toHaveBeenCalledExactlyOnceWith(
      detail.id,
      {
        name: detail.name,
        code: changedCode,
        interval_min: detail.interval_min,
        subscription_ids: ['subscription-1'],
      },
      expect.any(AbortSignal)
    );
    expect(screen.queryByText('Unsaved draft')).not.toBeInTheDocument();
    expect(localStorage.getItem(draftKey)).toBeNull();
  }
);

test('shows a save validation error and marks the syntax error line', async () => {
  const message = 'script:2: syntax error near x';
  vi.mocked(scripts.update).mockRejectedValue(
    new ApiError('validation', message, 422, 'code')
  );
  const { user } = renderApp(route);
  const editor = await findEditor();
  replaceCode(editor, 'local value = {}\nx');
  await user.click(saveButton());

  expect(await screen.findByRole('alert')).toHaveTextContent(message);
  expectLineTwoMarked(editor);
  expect(screen.getByText('Unsaved draft')).toBeVisible();
});

test('restores an autosaved draft with an unsaved notice', async () => {
  renderApp(route);
  replaceCode(await findEditor(), changedCode);
  fireEvent(window, new Event('pagehide'));
  cleanupApp();

  expect(localStorage.getItem(draftKey)).toBe(changedCode);
  renderApp(route);
  expect((await findEditor()).state.doc.toString()).toBe(changedCode);
  expect(await screen.findByText('Unsaved draft')).toBeVisible();
  expect(scripts.update).not.toHaveBeenCalled();
});

const trialSuccess: TrialResult = {
  ok: true,
  error: '',
  logs: ['trial log'],
  feed: {
    title: 'Trial feed',
    link: '',
    description: '',
    items: [
      {
        guid: '1',
        title: 'Headline',
        link: 'https://example.com/news',
        description: '<strong>Preview</strong>',
        pub_date: now,
      },
      {
        guid: '2',
        title: 'Mail item',
        link: 'mailto:news@example.com',
        description: '',
        pub_date: Date.UTC(2026, 11, 2, 12),
      },
    ],
  },
  xml: '<rss><channel /></rss>',
  elapsed_ms: 19,
};

const expectTrialItems = () => {
  expect(screen.getByRole('heading', { name: 'Headline' })).toBeVisible();
  expect(screen.getByRole('heading', { name: 'Mail item' })).toBeVisible();
  expect(
    screen.getByRole('link', { name: 'https://example.com/news' })
  ).toHaveAttribute('href', 'https://example.com/news');
  expect(screen.getByText('mailto:news@example.com').closest('a')).toBeNull();
  const date = screen.getByText(/Dec 1, 2026/);
  expect(date).toHaveAttribute('datetime', new Date(now).toISOString());
  const description = screen.getByTitle('Item description');
  expect(description.tagName).toBe('IFRAME');
  expect(description).toHaveAttribute('sandbox', '');
  expect(description.getAttribute('srcdoc')).toContain(
    '<strong>Preview</strong>'
  );
};

test('trials the draft and current selection and renders the result', async () => {
  const run = deferred<TrialResult>();
  vi.mocked(scripts.trial).mockReturnValue(run.promise);
  const { user } = renderApp(route);
  replaceCode(await findEditor(), changedCode);
  await user.click(screen.getByRole('checkbox', { name: 'Example News' }));
  await user.click(screen.getByRole('checkbox', { name: 'Other News' }));
  const button = screen.getByRole('button', { name: 'Trial run' });
  await user.click(button);

  expect(await screen.findByText('Running trial…')).toBeVisible();
  expect(button).toBeDisabled();
  expect(scripts.trial).toHaveBeenCalledExactlyOnceWith(
    {
      script_id: detail.id,
      code: changedCode,
      subscription_ids: [secondSubscription.id],
    },
    expect.any(AbortSignal)
  );
  run.resolve(trialSuccess);
  expect(
    await screen.findByRole('heading', { name: 'Trial result' })
  ).toBeVisible();
  expectTrialItems();
  expect(screen.getByText('trial log', { selector: 'pre' })).toBeVisible();
  expect(screen.getByText(trialSuccess.xml, { selector: 'pre' })).toBeVisible();
  expect(screen.getByText('Elapsed: 19 ms')).toBeVisible();
  expect(button).toBeEnabled();
  expect(scripts.update).not.toHaveBeenCalled();
});

test('shows the invalid-return error from a new script trial', async () => {
  const message = 'script:2: invalid return value: expected a table';
  vi.mocked(scripts.trial).mockResolvedValue({
    ...trialSuccess,
    ok: false,
    error: message,
    feed: null,
    xml: '',
  });
  const { user } = renderApp('/scripts/new');
  const editor = await findEditor();
  const code = '-- invalid result\nreturn nil';
  replaceCode(editor, code);
  await user.click(screen.getByRole('button', { name: 'Trial run' }));

  expect(await screen.findByRole('alert')).toHaveTextContent(message);
  expect(scripts.trial).toHaveBeenCalledExactlyOnceWith(
    { code, subscription_ids: [] },
    expect.any(AbortSignal)
  );
  expectLineTwoMarked(editor);
  expect(
    screen.queryByRole('heading', { name: 'Items' })
  ).not.toBeInTheDocument();
  expect(scripts.create).not.toHaveBeenCalled();
});

test('renders script documentation and copies the raw Markdown', async () => {
  const markdown = '# Lua API\n\nUse `ctx.log`.';
  vi.mocked(scripts.getScriptDocs).mockResolvedValue(markdown);
  const { user } = renderApp(route);

  expect(await screen.findByRole('heading', { name: 'Lua API' })).toBeVisible();
  expect(screen.getByText('ctx.log', { selector: 'code' })).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Copy Markdown' }));
  expect(await navigator.clipboard.readText()).toBe(markdown);
});

test('requires confirmation before deleting a script', async () => {
  vi.mocked(scripts.remove).mockResolvedValue(undefined);
  const { user } = renderApp(route);
  replaceCode(await findEditor(), changedCode);
  const button = screen.getByRole('button', { name: 'Delete script' });
  await user.click(button);
  const dialog = await screen.findByRole('dialog');
  await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
  await waitFor(() => expect(dialog).not.toBeInTheDocument());
  expect(scripts.remove).not.toHaveBeenCalled();

  await user.click(button);
  const confirmation = await screen.findByRole('dialog');
  await user.click(
    within(confirmation).getByRole('button', { name: 'Delete script' })
  );
  expect(await screen.findByRole('heading', { name: 'Home' })).toBeVisible();
  expect(scripts.remove).toHaveBeenCalledExactlyOnceWith(
    detail.id,
    expect.any(AbortSignal)
  );
  expect(localStorage.getItem(draftKey)).toBeNull();
});
