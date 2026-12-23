import { screen, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError, getSettings, updateSettings } from '../src/api/client';
import { list } from '../src/api/feeds';
import * as scripts from '../src/api/scripts';
import { findEditor } from './editor';
import {
  makeFeed,
  makeScript,
  makeScriptDetail,
  makeSettings,
  mockScriptDetail,
  unchangedSettings,
} from './fixtures';
import { renderApp } from './render';

const lockLabel = 'Output requires authentication';
const warning =
  'No one can read this protected feed until you set both an RSS username and password.';
const masked = '••••abcd';
const credentials = { rss_auth_username: 'reader', rss_auth_password: masked };
const script = makeScriptDetail();
const scriptPath = `/scripts/${script.id}`;
const saveSettings = () =>
  screen.getByRole('button', { name: 'Save settings' });

const openAuthSettings = async () => {
  const { user } = renderApp('/settings');
  const auth = within(
    await screen.findByRole('region', { name: 'Output authentication' })
  );

  return {
    user,
    username: auth.getByRole('textbox', { name: 'Username' }),
    password: auth.getByLabelText('Password'),
  };
};

test('a protection error selects Settings and focuses the output switch', async () => {
  mockScriptDetail(script);
  vi.mocked(scripts.update).mockRejectedValueOnce(
    new ApiError('validation', 'Invalid protection', 422, 'auth_required')
  );
  const { user } = renderApp(scriptPath);
  await findEditor();
  await user.click(screen.getByRole('button', { name: 'Save' }));
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Invalid protection'
  );
  expect(screen.getByRole('tabpanel', { name: 'Settings' })).toBeVisible();
  expect(screen.getByRole('switch', { name: lockLabel })).toHaveFocus();
});

test.each([true, false])(
  'saves an explicit auth_required value of %s and updates the header lock',
  async (required) => {
    mockScriptDetail({ ...script, auth_required: !required });
    vi.mocked(list).mockResolvedValue([makeFeed()]);
    const { user } = renderApp(scriptPath);
    await findEditor();
    await user.click(screen.getByRole('tab', { name: 'Settings' }));
    const toggle = screen.getByRole('switch', { name: lockLabel });
    expect(toggle).toHaveAttribute('aria-checked', String(!required));
    expect(screen.queryAllByRole('img', { name: lockLabel })).toHaveLength(
      required ? 0 : 1
    );
    await user.click(toggle);
    await user.click(screen.getByRole('button', { name: 'Save' }));

    expect(await screen.findByText('Script saved.')).toBeVisible();
    expect(scripts.update).toHaveBeenCalledExactlyOnceWith(
      script.id,
      {
        name: script.name,
        code: script.code,
        feed_ids: script.feed_ids,
        interval_min: script.interval_min,
        timeout_sec: null,
        memory_mib: null,
        cache_mib: null,
        auth_required: required,
        status: 'active',
      },
      expect.any(AbortSignal)
    );
    expect(screen.queryAllByRole('img', { name: lockLabel })).toHaveLength(
      required ? 1 : 0
    );
  }
);

test.each([
  ['', masked, true],
  ['reader', '', true],
  ['reader', masked, false],
])(
  'checks warning visibility with username %j and masked password %j',
  async (username, password, missing) => {
    mockScriptDetail(script);
    vi.mocked(getSettings).mockResolvedValue({
      ...makeSettings(),
      rss_auth_username: username,
      rss_auth_password: password,
    });
    const { user } = renderApp(scriptPath);
    await user.click(await screen.findByRole('tab', { name: 'Settings' }));
    expect(screen.queryByText(warning)).not.toBeInTheDocument();
    const toggle = screen.getByRole('switch', { name: lockLabel });
    await user.click(toggle);
    if (missing) {
      expect(screen.getByText(warning)).toBeVisible();
      expect(
        screen.getByRole('link', { name: 'Go to Settings' })
      ).toHaveAttribute('href', '/settings');
    } else {
      expect(screen.queryByText(warning)).not.toBeInTheDocument();
    }
    await user.click(toggle);
    expect(screen.queryByText(warning)).not.toBeInTheDocument();
  }
);

test('shows the output lock only on authenticated home rows', async () => {
  const locked = makeScript({
    id: 'locked',
    name: 'Private feed',
    auth_required: true,
  });
  const unlocked = makeScript();
  vi.mocked(scripts.list).mockResolvedValue([locked, unlocked]);
  renderApp('/');

  const region = await screen.findByRole('region', { name: 'Scripts' });
  const rows = within(region).getAllByRole('listitem');
  expect(rows).toHaveLength(2);
  for (const [row, entry] of rows.map(
    (row, index) => [row, [locked, unlocked][index]] as const
  )) {
    expect(within(row).getByRole('link', { name: entry.name })).toBeVisible();
    expect(within(row).queryAllByRole('img', { name: lockLabel })).toHaveLength(
      Number(entry.auth_required)
    );
  }
});

test('saves output username and password and shows the returned mask', async () => {
  const raw = 'sample-password-abcd';
  vi.mocked(updateSettings).mockResolvedValue({
    ...makeSettings(),
    ...credentials,
  });
  const { user, username, password } = await openAuthSettings();
  await user.type(username, credentials.rss_auth_username);
  await user.type(password, raw);
  await user.click(saveSettings());

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(updateSettings).toHaveBeenCalledExactlyOnceWith(
    {
      ...unchangedSettings(makeSettings()),
      ...credentials,
      rss_auth_password: raw,
    },
    expect.any(AbortSignal)
  );
  expect(screen.getByRole('textbox', { name: 'Username' })).toHaveValue(
    credentials.rss_auth_username
  );
  expect(screen.getByLabelText('Password')).toHaveValue('');
  expect(screen.getByText(/Saved password \(••••abcd\)/)).toBeVisible();
});

test.each([false, true])(
  'preserves or clears the saved password when clear is %s',
  async (clear) => {
    const initial = { ...makeSettings(), ...credentials };
    vi.mocked(getSettings).mockResolvedValue(initial);
    vi.mocked(updateSettings).mockResolvedValue({
      ...initial,
      rss_auth_password: clear ? '' : masked,
    });
    const { user, password } = await openAuthSettings();
    expect(password).toHaveValue('');
    expect(password).toHaveAttribute(
      'placeholder',
      'Leave empty to keep the saved password'
    );
    expect(screen.getByText(/Saved password \(••••abcd\)/)).toBeVisible();
    await user.click(
      clear
        ? screen.getByRole('button', { name: 'Delete password' })
        : saveSettings()
    );

    expect(await screen.findByText('Settings saved.')).toBeVisible();
    expect(updateSettings).toHaveBeenCalledExactlyOnceWith(
      {
        ...unchangedSettings(initial),
        rss_auth_password: clear ? '' : null,
      },
      expect.any(AbortSignal)
    );
    expect(
      screen.queryAllByRole('button', { name: 'Delete password' })
    ).toHaveLength(clear ? 0 : 1);
  }
);

test.each([
  ['rss_auth_username', 'Username', 'must not contain a colon'],
  ['rss_auth_password', 'Password', 'must be at least 16 characters'],
])(
  'focuses the output authentication field for a server error on %s',
  async (field, label, message) => {
    vi.mocked(updateSettings).mockRejectedValue(
      new ApiError('validation', message, 422, field)
    );
    const { user } = renderApp('/settings');
    await user.click(
      await screen.findByRole('button', { name: 'Save settings' })
    );

    expect(await screen.findByRole('alert')).toHaveTextContent(message);
    const auth = screen.getByRole('region', { name: 'Output authentication' });
    expect(auth).toBeVisible();
    const input = within(auth).getByLabelText(label);
    expect(input).toHaveFocus();
    expect(input).toBeInvalid();
  }
);
