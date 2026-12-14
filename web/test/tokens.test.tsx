import { screen, waitFor, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { create, getApiDocs, list, remove } from '../src/api/tokens';
import type { ApiToken } from '../src/api/types';
import { renderApp } from './render';

const now = Date.UTC(2026, 0, 15, 12);

const token: ApiToken = {
  id: 'token-1',
  name: 'Reader',
  hint: 'abcd',
  created_at: now - 60_000,
  expires_at: null,
  last_used_at: null,
  expired: false,
};

const plaintext = 'example-plaintext-token-abcd';

const expectPlaintextAbsentFromStorage = () => {
  for (const storage of [localStorage, sessionStorage]) {
    for (let index = 0; index < storage.length; index++) {
      const key = storage.key(index) ?? '';
      expect(key).not.toContain(plaintext);
      expect(storage.getItem(key) ?? '').not.toContain(plaintext);
    }
  }
};

const expectPlaintextAbsentFromFields = () => {
  const fields = document.querySelectorAll<
    HTMLInputElement | HTMLTextAreaElement
  >('input, textarea');
  for (const field of fields) {
    expect(field.value).not.toContain(plaintext);
  }
};

const findHeaderCreate = (main: ReturnType<typeof within>) =>
  main.findByText('Create token', { selector: 'header button' });

const openCreate = async () => {
  const { user } = renderApp('/tokens');
  const main = within(await screen.findByRole('main'));
  await user.click(await findHeaderCreate(main));
  const dialog = await screen.findByRole('dialog', { name: 'Create token' });
  const editor = within(dialog);
  const name = editor.getByRole('textbox', { name: 'Name' });
  const submit = editor.getByRole('button', { name: 'Create token' });
  await user.type(name, token.name);

  return { user, dialog, editor, name, submit };
};

test('navigates to API tokens from the sidebar', async () => {
  const { user } = renderApp('/');
  const link = await screen.findByRole('link', { name: 'API tokens' });
  await user.click(link);

  expect(
    await screen.findByRole('heading', { name: 'API tokens' })
  ).toBeVisible();
  expect(location.pathname).toBe('/tokens');
  expect(link).toHaveAttribute('aria-current', 'page');
});

test('offers to create a token from the empty state', async () => {
  const { user } = renderApp('/tokens');
  const main = within(await screen.findByRole('main'));
  expect(await main.findByText('No API tokens yet')).toBeVisible();
  expect(await findHeaderCreate(main)).toBeVisible();
  const emptyCreate = within(
    main.getByRole('region', { name: 'No API tokens yet' })
  ).getByRole('button', { name: 'Create token' });
  expect(emptyCreate).toBeVisible();
  await user.click(emptyCreate);
  expect(
    await screen.findByRole('dialog', { name: 'Create token' })
  ).toBeVisible();
});

test('lists token hints, timestamps, and expiry status in server order', async () => {
  const expired = {
    ...token,
    id: 'token-2',
    name: 'Old integration',
    hint: 'wxyz',
    created_at: now - 86_400_000,
    expires_at: now - 3_600_000,
    last_used_at: now - 7_200_000,
    expired: true,
  };
  vi.mocked(list).mockResolvedValue([token, expired]);
  renderApp('/tokens');
  const currentName = await screen.findByRole('heading', { name: token.name });
  const rows = screen
    .getAllByRole('listitem')
    .filter((row) => row.closest('main'));
  expect(rows).toHaveLength(2);
  expect(rows[0]).toContainElement(currentName);
  const current = within(rows[0]);
  expect(current.getByText('••••abcd')).toBeVisible();
  expect(current.getByText('Never expires')).toBeVisible();
  expect(current.getByText('Never used')).toBeVisible();
  expect(current.queryByText('Expired')).not.toBeInTheDocument();
  expect(rows[0].querySelector('time')).toHaveAttribute(
    'datetime',
    new Date(token.created_at).toISOString()
  );
  const old = within(rows[1]);
  expect(old.getByRole('heading', { name: expired.name })).toBeVisible();
  expect(old.getByText('••••wxyz')).toBeVisible();
  expect(old.getByText('Expired')).toBeVisible();
  expect(
    Array.from(rows[1].querySelectorAll('time'), (time) => time.dateTime)
  ).toEqual(
    [expired.created_at, expired.expires_at, expired.last_used_at].map((time) =>
      new Date(time).toISOString()
    )
  );
});

test('shows the expired badge when a listed token reaches its expiry', async () => {
  vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] });
  try {
    vi.setSystemTime(now);
    vi.mocked(list).mockResolvedValue([{ ...token, expires_at: now + 10_000 }]);
    renderApp('/tokens');
    await screen.findByRole('heading', { name: token.name });
    expect(screen.queryByText('Expired')).not.toBeInTheDocument();

    await vi.advanceTimersByTimeAsync(30_000);

    expect(screen.getByText('Expired')).toBeVisible();
    expect(list).toHaveBeenCalledTimes(1);
  } finally {
    vi.useRealTimers();
  }
});

test('creates a one-day token, copies the result, and clears it when done', async () => {
  vi.mocked(list).mockResolvedValueOnce([]).mockResolvedValue([token]);
  vi.mocked(create).mockResolvedValue({ ...token, token: plaintext });
  const { user, dialog, editor, submit } = await openCreate();
  expect(editor.getByRole('radio', { name: '1 day' })).toBeChecked();
  const clock = vi.spyOn(Date, 'now').mockReturnValue(now);
  try {
    await user.click(submit);
  } finally {
    clock.mockRestore();
  }
  const secret = await editor.findByRole('textbox', { name: 'Token' });
  expect(create).toHaveBeenCalledExactlyOnceWith(
    { name: token.name, expires_at: now + 86_400_000 },
    expect.any(AbortSignal)
  );
  expect(secret).toHaveValue(plaintext);
  expectPlaintextAbsentFromStorage();
  expect(secret).toHaveAttribute('readonly');
  expect(secret).toHaveAccessibleDescription(/won’t be able to see it again/);
  expect(list).toHaveBeenCalledTimes(1);
  await user.click(editor.getByRole('button', { name: 'Copy token' }));
  expect(await navigator.clipboard.readText()).toBe(plaintext);
  const base = `${location.origin}/external/api/v1`;
  expect(editor.getByText(base)).toBeVisible();
  await user.click(editor.getByRole('button', { name: 'Copy curl command' }));
  expect(await navigator.clipboard.readText()).toBe(
    `curl -sS -H "Authorization: Bearer $MOONFEED_TOKEN" ${base}/scripts`
  );

  await user.click(editor.getByRole('button', { name: 'Done' }));
  expect(
    await screen.findByRole('heading', { name: token.name })
  ).toBeVisible();
  expect(list).toHaveBeenCalledTimes(2);
  expect(dialog).not.toBeInTheDocument();
  expectPlaintextAbsentFromStorage();
  expectPlaintextAbsentFromFields();
  expect(screen.queryByDisplayValue(plaintext)).not.toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Create token' }));
  expect(
    await screen.findByRole('dialog', { name: 'Create token' })
  ).toBeVisible();
  expect(screen.queryByDisplayValue(plaintext)).not.toBeInTheDocument();
});

test('warns about a token with no expiry and sends null', async () => {
  vi.mocked(create).mockResolvedValue({ ...token, token: plaintext });
  const { user, editor, submit } = await openCreate();
  await user.click(editor.getByRole('radio', { name: 'Never expires' }));
  expect(editor.getByRole('status')).toHaveTextContent(
    'This token stays valid until you delete it.'
  );
  await user.click(submit);

  expect(await editor.findByDisplayValue(plaintext)).toBeVisible();
  expect(create).toHaveBeenCalledExactlyOnceWith(
    { name: token.name, expires_at: null },
    expect.any(AbortSignal)
  );
});

test('shows a server validation error on the name field and clears it on edit', async () => {
  vi.mocked(create).mockRejectedValue(
    new ApiError('validation', 'Name is too long.', 400, 'name')
  );
  const { user, editor, name, submit } = await openCreate();
  await user.click(submit);

  expect(await editor.findByRole('alert')).toHaveTextContent(
    'Check the information you entered. Name is too long.'
  );
  expect(name).toHaveAccessibleDescription(/Name is too long/);
  expect(name).toHaveAttribute('aria-invalid', 'true');
  expect(name).toHaveValue(token.name);
  await user.type(name, ' 2');
  await waitFor(() =>
    expect(editor.queryByRole('alert')).not.toBeInTheDocument()
  );
  expect(name).not.toHaveAttribute('aria-invalid');
});

test('deletes a token only after confirmation and reloads the list', async () => {
  vi.mocked(list).mockResolvedValueOnce([token]).mockResolvedValue([]);
  vi.mocked(remove).mockResolvedValue(undefined);
  const { user } = renderApp('/tokens');
  await user.click(
    await screen.findByRole('button', { name: 'Delete Reader' })
  );
  const dialog = within(
    await screen.findByRole('dialog', { name: 'Delete “Reader”?' })
  );
  expect(
    dialog.getByText('Clients using this token will stop working immediately.')
  ).toBeVisible();
  expect(remove).not.toHaveBeenCalled();
  await user.click(dialog.getByRole('button', { name: 'Delete' }));

  expect(await screen.findByText('No API tokens yet')).toBeVisible();
  expect(screen.getByText('Token deleted.')).toBeVisible();
  expect(remove).toHaveBeenCalledExactlyOnceWith(
    token.id,
    expect.any(AbortSignal)
  );
  expect(list).toHaveBeenCalledTimes(2);
});

test('loads API documentation on open, renders it, and copies the raw Markdown', async () => {
  const markdown = '# External API\n\nUse a `Bearer` token.';
  vi.mocked(getApiDocs).mockResolvedValue(markdown);
  const { user } = renderApp('/tokens');
  const opener = await screen.findByRole('button', {
    name: 'API documentation',
  });
  expect(getApiDocs).not.toHaveBeenCalled();
  await user.click(opener);

  const dialog = within(
    await screen.findByRole('dialog', { name: 'API documentation' })
  );
  expect(
    await dialog.findByRole('heading', { name: 'External API' })
  ).toBeVisible();
  expect(dialog.getByText('Bearer', { selector: 'code' })).toBeVisible();
  expect(getApiDocs).toHaveBeenCalledExactlyOnceWith(expect.any(AbortSignal));
  await user.click(dialog.getByRole('button', { name: 'Copy Markdown' }));
  expect(await navigator.clipboard.readText()).toBe(markdown);
  await user.click(dialog.getByRole('button', { name: 'Dismiss' }));
  await waitFor(() =>
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  );
  expect(opener).toHaveFocus();
});
