import type { EditorView } from '@codemirror/view';
import { fireEvent, screen } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { list } from '../src/api/feeds';
import * as scripts from '../src/api/scripts';
import type { TrialResult } from '../src/api/types';
import { findEditor, replaceCode } from './editor';
import {
  deferred,
  makeFeed,
  makeScriptDetail,
  mockScriptDetail,
  now,
  trialSuccess,
} from './fixtures';
import { cleanupApp, renderApp } from './render';

type User = ReturnType<typeof renderApp>['user'];

const detail = makeScriptDetail();
const route = `/scripts/${detail.id}`;
const draftKey = `moonfeed.draft.${detail.id}`;
const changedCode = '-- edited\nreturn { items = {} }';
const secondFeed = makeFeed({ id: 'feed-2', name: 'Other News' });

beforeEach(() => {
  mockScriptDetail(detail);
  vi.mocked(list).mockResolvedValue([makeFeed(), secondFeed]);
});

const saveButton = () => screen.getByRole('button', { name: 'Save' });

const expectLineTwoMarked = (editor: EditorView) => {
  const lines = editor.contentDOM.querySelectorAll('.cm-line');
  expect(lines).toHaveLength(2);
  expect(lines[0]).not.toHaveClass('bg-error/20!');
  expect(lines[1]).toHaveClass('bg-error/20!');
};

const draft = {
  name: detail.name,
  code: changedCode,
  interval_min: detail.interval_min,
  timeout_sec: null,
  memory_mib: null,
  cache_mib: null,
  auth_required: false,
  feed_ids: ['feed-1'],
};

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

test.each([
  ['the current settings', 30],
  ['all limits inherited', null],
  ['a custom interval equal to the global default', 60],
])(
  'creates a script with %s and opens its detail route',
  async (_, interval) => {
    const created = makeScriptDetail({
      name: 'Evening news',
      code: changedCode,
      interval_min: interval,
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
    if (interval !== null) {
      await overrideGlobalInterval(user, String(interval));
    }

    await user.click(screen.getByRole('checkbox', { name: 'Example News' }));
    await user.click(saveButton());

    expect(
      await screen.findByRole('heading', { name: created.name })
    ).toBeVisible();
    expect(window.location.pathname).toBe(route);
    expect(scripts.create).toHaveBeenCalledExactlyOnceWith(
      { ...draft, name: created.name, interval_min: interval },
      expect.any(AbortSignal)
    );
    expect(scripts.get).toHaveBeenCalledExactlyOnceWith(
      created.id,
      expect.any(AbortSignal)
    );
    expect(localStorage.getItem('moonfeed.draft.new')).toBeNull();
  }
);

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
      draft,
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

test('flushes a draft on unmount and restores it with an unsaved notice', async () => {
  renderApp(route);
  replaceCode(await findEditor(), changedCode);
  expect(localStorage.getItem(draftKey)).toBeNull();
  cleanupApp();

  expect(localStorage.getItem(draftKey)).toBe(changedCode);
  renderApp(route);
  expect((await findEditor()).state.doc.toString()).toBe(changedCode);
  expect(await screen.findByText('Unsaved draft')).toBeVisible();
  expect(scripts.update).not.toHaveBeenCalled();
});

const expectTrialItems = async (user: User) => {
  const headline = screen.getByRole('heading', { name: 'Headline', level: 4 });
  const mail = screen.getByRole('heading', { name: 'Mail item', level: 4 });
  expect(headline).toBeVisible();
  expect(mail).toBeVisible();
  const time = headline.closest('li')?.querySelector('time');
  expect(time).toHaveAttribute('datetime', new Date(now).toISOString());
  const localDateTime = new Intl.DateTimeFormat('en', {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(now);
  expect(time).toHaveAttribute('title', localDateTime);
  const preview = screen.getByText('Preview', { selector: 'strong' });
  expect(preview).not.toBeVisible();

  await user.click(headline);
  expect(preview).toBeVisible();
  const news = screen.getByRole('link', { name: 'https://example.com/news' });
  expect(news).toBeVisible();
  expect(news).toHaveAttribute('href', 'https://example.com/news');
  expect(screen.getByText('GUID: 1')).toBeVisible();

  await user.click(mail);
  const mailto = 'mailto:news@example.com';
  expect(screen.getByText(mailto)).toBeVisible();
  expect(screen.queryByRole('link', { name: mailto })).not.toBeInTheDocument();
  expect(screen.getByText('No content')).toBeVisible();
};

const expectTrialResult = async (user: User) => {
  const heading = await screen.findByText('Trial result', { selector: 'h2' });
  expect(heading).toBeVisible();
  const status = heading.closest('section')?.querySelector('p[role="status"]');
  expect(status).toHaveTextContent(/Succeeded\s*·\s*2 items\s*·\s*took 19 ms/);
  expect(screen.getByRole('heading', { name: 'Trial feed' })).toBeVisible();
  const link = { name: 'https://example.com/' };
  expect(screen.getByRole('link', link)).toBeVisible();
  expect(screen.getByText('Trial description')).toBeVisible();
  const latest = screen.getByText('Latest item').parentElement;
  const mailDate = new Date(Date.UTC(2026, 11, 2, 12));
  expect(latest?.querySelector('time')).toHaveAttribute(
    'datetime',
    mailDate.toISOString()
  );
  await expectTrialItems(user);
  expect(screen.queryByText('Raw XML')).not.toBeInTheDocument();
  const logs = screen.getByRole('region', { name: 'Trial logs' });
  expect(logs).toHaveTextContent('trial log');
};

const overrideDraftLimits = async (user: User) => {
  for (const [label, override] of [
    ['Run timeout', '90'],
    ['Memory limit', '64'],
  ] as const) {
    const field = screen.getByRole('spinbutton', { name: label });
    await user.click(
      screen.getByRole('switch', { name: `Use global default for ${label}` })
    );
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

const code = '-- invalid result\nreturn nil';
const error = 'script:2: invalid return value: expected a table';
const failure = { ...trialSuccess, ok: false, error, feed: null, xml: '' };

const trialInvalidCode = async () => {
  const { user } = renderApp('/scripts/new');
  const editor = await findEditor();
  replaceCode(editor, code);
  await user.click(screen.getByRole('button', { name: 'Trial run' }));
  return editor;
};

test('scrolls to the result for a stale error', async ({ onTestFinished }) => {
  const run = deferred<TrialResult>();
  vi.mocked(scripts.trial).mockReturnValue(run.promise);
  const editor = await trialInvalidCode();
  expect(await screen.findByText('Running trial…')).toBeVisible();
  replaceCode(editor, changedCode);

  const scroll = vi.spyOn(HTMLElement.prototype, 'scrollIntoView');
  onTestFinished(() => scroll.mockRestore());
  run.resolve(failure);
  expect(await screen.findByRole('alert')).toHaveTextContent(error);
  const heading = screen.getByRole('heading', { name: 'Trial result' });
  await vi.waitFor(() => expect(scroll.mock.contexts).toContain(heading));
  const lines = editor.contentDOM.querySelectorAll('.cm-line');
  expect(lines).toHaveLength(2);
  for (const line of lines) expect(line).not.toHaveClass('bg-error/20!');
});

test('shows the invalid-return error from a new script trial', async () => {
  vi.mocked(scripts.trial).mockResolvedValue(failure);
  const editor = await trialInvalidCode();

  const alert = await screen.findByRole('alert');
  expect(alert).toHaveTextContent(error);
  expect(scripts.trial).toHaveBeenCalledExactlyOnceWith(
    { code, feed_ids: [] },
    expect.any(AbortSignal)
  );
  const [[request]] = vi.mocked(scripts.trial).mock.calls;
  expect(request).not.toHaveProperty('timeout_sec');
  expect(request).not.toHaveProperty('memory_mib');
  expectLineTwoMarked(editor);
  const status = alert.closest('section')?.querySelector('p[role="status"]');
  expect(status).toHaveTextContent('Failed');
  const items = { name: /^Items\b/, level: 3 };
  expect(screen.queryByRole('heading', items)).not.toBeInTheDocument();
  expect(scripts.create).not.toHaveBeenCalled();
});
