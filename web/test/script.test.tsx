import { EditorView } from '@codemirror/view';
import { fireEvent, screen, within } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { list } from '../src/api/feeds';
import * as scripts from '../src/api/scripts';
import type { TrialResult } from '../src/api/types';
import {
  deferred,
  makeFeed,
  makeScriptDetail,
  now,
  trialSuccess,
} from './fixtures';
import { cleanupApp, renderApp } from './render';

const detail = makeScriptDetail();
const route = `/scripts/${detail.id}`;
const draftKey = `moonfeed.draft.${detail.id}`;
const changedCode = '-- edited\nreturn { items = {} }';
const secondFeed = makeFeed({ id: 'feed-2', name: 'Other News' });

beforeEach(() => {
  vi.mocked(scripts.get).mockResolvedValue(detail);
  vi.mocked(list).mockResolvedValue([makeFeed(), secondFeed]);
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

const overrideGlobalInterval = async (
  user: ReturnType<typeof renderApp>['user'],
  value: string
) => {
  const useGlobal = screen.getByRole('switch', {
    name: 'Run interval Use global default',
  });
  expect(useGlobal).toBeChecked();
  const inheritedInterval = screen.getByRole('spinbutton', {
    name: 'Run interval',
  });
  expect(inheritedInterval).toBeVisible();
  expect(inheritedInterval).toBeDisabled();
  expect(inheritedInterval).toHaveValue(60);
  await user.click(useGlobal);
  const interval = screen.getByRole('spinbutton', { name: 'Run interval' });
  expect(interval).toBeEnabled();
  expect(interval).toHaveValue(60);
  await user.clear(interval);
  await user.type(interval, value);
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
  await user.click(screen.getByRole('tab', { name: 'Settings' }));
  await user.type(
    screen.getByRole('textbox', { name: 'Script name' }),
    created.name
  );
  await overrideGlobalInterval(user, '30');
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
      timeout_sec: null,
      memory_mib: null,
      cache_mib: null,
      feed_ids: ['feed-1'],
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
    replaceCode(editor, changedCode);
    expect(await screen.findByText('Unsaved draft')).toBeVisible();
    await user.click(screen.getByRole('tab', { name: 'Settings' }));
    expect(
      screen.getByRole('checkbox', { name: 'Example News' })
    ).toBeChecked();
    if (method === 'button') {
      await user.click(saveButton());
    } else {
      fireEvent.keyDown(screen.getByRole('textbox', { name: 'Script name' }), {
        key: 's',
        ctrlKey: true,
      });
    }

    expect(await screen.findByText('Script saved.')).toBeVisible();
    expect(scripts.update).toHaveBeenCalledExactlyOnceWith(
      detail.id,
      {
        name: detail.name,
        code: changedCode,
        interval_min: detail.interval_min,
        timeout_sec: null,
        memory_mib: null,
        cache_mib: null,
        feed_ids: ['feed-1'],
      },
      expect.any(AbortSignal)
    );
    await user.click(screen.getByRole('tab', { name: 'Code' }));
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
  await user.click(screen.getByRole('tab', { name: 'Settings' }));
  await user.click(saveButton());

  expect(await screen.findByRole('alert')).toHaveTextContent(message);
  expect(
    screen.getByRole('tab', { name: 'Code', selected: true })
  ).toBeVisible();
  expect(editor.contentDOM).toHaveFocus();
  expectLineTwoMarked(editor);
  expect(screen.getByText('Unsaved draft')).toBeVisible();
  replaceCode(editor, changedCode);
  const lines = editor.contentDOM.querySelectorAll('.cm-line');
  expect(lines).toHaveLength(2);
  expect(lines[1]).not.toHaveClass('bg-error/20!');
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

const expectTrialItems = () => {
  const headline = screen.getByRole('heading', { name: 'Headline' });
  const mail = screen.getByRole('heading', { name: 'Mail item' });
  expect(headline).toBeVisible();
  expect(mail).toBeVisible();
  expect(within(headline).getByRole('link')).toHaveAttribute(
    'href',
    'https://example.com/news'
  );
  expect(within(mail).queryByRole('link')).not.toBeInTheDocument();
  const row = screen
    .getAllByRole('listitem')
    .find((item) => item.contains(headline));
  expect(row?.querySelector('time')).toHaveAttribute(
    'datetime',
    new Date(now).toISOString()
  );
  expect(row?.querySelector('time')).toHaveAttribute(
    'title',
    expect.stringContaining('Dec 1, 2026')
  );
  expect(screen.getByText('Preview', { selector: 'strong' })).toBeVisible();
};

const expectTrialResult = async (
  user: ReturnType<typeof renderApp>['user']
) => {
  expect(
    await screen.findByRole('heading', { name: 'Trial result' })
  ).toBeVisible();
  expectTrialItems();
  await user.click(screen.getByText('Raw XML', { selector: 'summary' }));
  expect(screen.getByText('trial log', { selector: 'pre' })).toBeVisible();
  expect(screen.getByText(trialSuccess.xml, { selector: 'pre' })).toBeVisible();
  expect(screen.getByText('Elapsed: 19 ms')).toBeVisible();
};

const overrideDraftLimits = async (
  user: ReturnType<typeof renderApp>['user']
) => {
  for (const [label, override] of [
    ['Run timeout', '90'],
    ['Memory limit', '64'],
  ] as const) {
    await user.click(
      screen.getByRole('switch', {
        name: `${label} Use global default`,
      })
    );
    const field = screen.getByRole('spinbutton', { name: label });
    await user.clear(field);
    await user.type(field, override);
  }
};

test('trials the draft limits and feed selection and renders the result', async () => {
  const run = deferred<TrialResult>();
  vi.mocked(scripts.trial).mockReturnValue(run.promise);
  vi.mocked(scripts.get).mockResolvedValue({ ...detail, status: 'paused' });
  const { user } = renderApp(route);
  replaceCode(await findEditor(), changedCode);
  await user.click(screen.getByRole('tab', { name: 'Settings' }));
  await user.click(screen.getByRole('checkbox', { name: 'Example News' }));
  await user.click(screen.getByRole('checkbox', { name: 'Other News' }));
  await overrideDraftLimits(user);
  await user.click(screen.getByRole('tab', { name: 'Code' }));
  const button = screen.getByRole('button', { name: 'Trial run' });
  await user.click(button);

  expect(await screen.findByText('Running trial…')).toBeVisible();
  expect(button).toBeDisabled();
  expect(scripts.trial).toHaveBeenCalledExactlyOnceWith(
    {
      script_id: detail.id,
      code: changedCode,
      feed_ids: [secondFeed.id],
      timeout_sec: 90,
      memory_mib: 64,
    },
    expect.any(AbortSignal)
  );
  run.resolve(trialSuccess);
  await expectTrialResult(user);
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
    { code, feed_ids: [] },
    expect.any(AbortSignal)
  );
  expectLineTwoMarked(editor);
  expect(
    screen.queryByRole('heading', { name: 'Items' })
  ).not.toBeInTheDocument();
  expect(scripts.create).not.toHaveBeenCalled();
});
