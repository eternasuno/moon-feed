import { screen, waitFor, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { create, get, list } from '../src/api/scripts';
import { deferred, makeScript, makeScriptDetail } from './fixtures';
import { renderApp } from './render';

const copied = {
  code: 'return { title = "News", items = {} }',
  feed_ids: ['feed-2', 'feed-1'],
  interval_min: 90,
  timeout_sec: 120,
  memory_mib: 128,
  cache_mib: 32,
  auth_required: true,
};

const source = makeScriptDetail({ ...copied, id: 'source/id + copy?' });

const createdId = 'created/id + copy?';

const expectOpened = async (name: string) => {
  const input = await screen.findByRole<HTMLInputElement>('textbox', {
    name: 'Script name',
  });
  expect(window.location.pathname).toBe(
    `/scripts/${encodeURIComponent(createdId)}`
  );
  expect(input).toHaveValue(name);
  await waitFor(() => expect(input).toHaveFocus());
  expect(input.selectionStart).toBe(0);
  expect(input.selectionEnd).toBe(name.length);
};

test('creates an empty paused script with global defaults and opens it', async () => {
  const input = {
    name: 'Untitled script',
    code: '',
    feed_ids: [],
    interval_min: null,
    timeout_sec: null,
    memory_mib: null,
    cache_mib: null,
    auth_required: false,
    status: 'paused' as const,
  };
  const created = makeScriptDetail({ ...input, id: createdId });
  vi.mocked(create).mockResolvedValue(created);
  vi.mocked(get).mockResolvedValue(created);
  const { user } = renderApp('/');

  await user.click(await screen.findByRole('button', { name: 'New script' }));
  expect(vi.mocked(create).mock.calls).toStrictEqual([
    [input, expect.any(AbortSignal)],
  ]);
  await expectOpened(input.name);
});

test('loads the source before creating and opening a paused copy', async () => {
  const input = {
    ...copied,
    name: `${source.name} copy`,
    status: 'paused' as const,
  };
  const created = makeScriptDetail({ ...input, id: createdId });
  const loading = deferred<typeof source>();
  vi.mocked(list).mockResolvedValue([
    makeScript({ id: source.id, name: 'Old name' }),
  ]);
  vi.mocked(get)
    .mockReturnValueOnce(loading.promise)
    .mockResolvedValue(created);
  vi.mocked(create).mockResolvedValue(created);
  const { user } = renderApp('/');

  await user.click(
    await screen.findByRole('button', { name: 'Duplicate Old name' })
  );
  expect(get).toHaveBeenCalledExactlyOnceWith(
    source.id,
    expect.any(AbortSignal)
  );
  expect(create).not.toHaveBeenCalled();
  loading.resolve(source);
  await expectOpened(input.name);
  expect(vi.mocked(create).mock.calls).toStrictEqual([
    [input, expect.any(AbortSignal)],
  ]);
});

const renderActions = async () => {
  const other = makeScript({ id: 'other', name: 'Other' });
  vi.mocked(list).mockResolvedValue([source, other]);
  const { user } = renderApp('/');
  const duplicate = await screen.findByRole('button', {
    name: `Duplicate ${source.name}`,
  });
  const start = screen.getByRole('button', { name: 'New script' });
  const another = screen.getByRole('button', { name: 'Duplicate Other' });

  return { user, start, duplicate, buttons: [start, duplicate, another] };
};

const expectPending = (clicked: HTMLElement, buttons: Array<HTMLElement>) => {
  expect(clicked).toHaveAttribute('aria-busy', 'true');
  for (const button of buttons) {
    expect(button).toBeDisabled();
    if (button !== clicked)
      expect(button).not.toHaveAttribute('aria-busy', 'true');
  }
};

const expectRecovery = async (buttons: Array<HTMLElement>) => {
  const notices = screen.getByRole('region', { name: 'Notifications' });
  expect(
    await within(notices).findByText('The requested resource was not found.')
  ).toBeVisible();
  expect(window.location.pathname).toBe('/');
  for (const button of buttons) {
    expect(button).toBeEnabled();
    expect(button).not.toHaveAttribute('aria-busy', 'true');
  }
};

test('blocks repeat creation until a failed POST restores Home actions', async () => {
  const saving = deferred<typeof source>();
  vi.mocked(create).mockReturnValue(saving.promise);
  const { user, start, buttons } = await renderActions();
  await user.click(start);
  expectPending(start, buttons);
  await user.click(start);
  expect(create).toHaveBeenCalledTimes(1);
  expect(get).not.toHaveBeenCalled();

  saving.reject(new ApiError('not_found', 'Missing', 404));
  await expectRecovery(buttons);
});

test('blocks repeat duplication through both the source GET and POST', async () => {
  const loading = deferred<typeof source>();
  const saving = deferred<typeof source>();
  vi.mocked(get).mockReturnValue(loading.promise);
  vi.mocked(create).mockReturnValue(saving.promise);
  const { user, duplicate, buttons } = await renderActions();
  await user.click(duplicate);
  expectPending(duplicate, buttons);
  await user.click(duplicate);
  expect(create).not.toHaveBeenCalled();

  loading.resolve(source);
  await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
  expectPending(duplicate, buttons);
  await user.click(duplicate);
  expect(get).toHaveBeenCalledTimes(1);
  expect(create).toHaveBeenCalledTimes(1);
  saving.reject(new ApiError('not_found', 'Missing', 404));
  await expectRecovery(buttons);
});

test('reports a missing duplicate source on Home without creating a script', async () => {
  vi.mocked(get).mockRejectedValue(new ApiError('not_found', 'Missing', 404));
  const { user, duplicate, buttons } = await renderActions();
  await user.click(duplicate);
  await expectRecovery(buttons);
  expect(create).not.toHaveBeenCalled();
});
