import { fireEvent, screen, within } from '@testing-library/dom';
import { flush } from 'solid-js';
import { expect, test, vi } from 'vitest';
import { list, remove, update } from '../src/api/feeds';
import { list as listScripts } from '../src/api/scripts';
import { deferred, makeFeed, makeScript } from './fixtures';
import { renderApp } from './render';

const expectPendingDialog = async (
  dialog: HTMLElement,
  submit: HTMLElement,
  user: ReturnType<typeof renderApp>['user']
) => {
  const cancel = within(dialog).getByRole('button', { name: 'Cancel' });
  expect(dialog).toHaveAttribute('aria-busy', 'true');
  expect(cancel).toBeDisabled();
  expect(submit).toBeDisabled();
  await user.click(cancel);
  expect(fireEvent(dialog, new Event('cancel', { cancelable: true }))).toBe(
    false
  );
  flush();
  expect(dialog).toBeVisible();
};

const navigateHome = async () => {
  window.history.replaceState(null, '', '/');
  fireEvent.popState(window);
  expect(await screen.findByRole('heading', { name: 'Home' })).toBeVisible();
};

test('pending feed save blocks dismissal and re-submit and aborts on navigation', async () => {
  const feed = makeFeed();
  const response = deferred<typeof feed>();
  vi.mocked(list).mockResolvedValue([feed]);
  vi.mocked(update).mockReturnValue(response.promise);
  const { user } = renderApp('/feeds');
  await user.click(
    await screen.findByRole('button', { name: `Edit ${feed.name}` })
  );
  const dialog = await screen.findByRole('dialog', { name: 'Edit feed' });
  const editor = within(dialog);
  const save = editor.getByRole('button', { name: /^Save feed/ });
  const form = save.closest('form') as HTMLFormElement;
  await user.click(save);
  flush();

  await expectPendingDialog(dialog, save, user);
  expect(editor.getByRole('textbox', { name: 'Feed URL' })).toBeDisabled();
  fireEvent.submit(form);
  expect(update).toHaveBeenCalledTimes(1);
  const signal = vi.mocked(update).mock.calls[0]?.[2];
  expect(signal?.aborted).toBe(false);

  await navigateHome();
  expect(signal?.aborted).toBe(true);
  expect(dialog).not.toBeInTheDocument();
  response.resolve({ ...feed, name: 'Late update' });
  await response.promise;
  flush();
  expect(screen.queryByText('Feed saved.')).not.toBeInTheDocument();
  expect(list).toHaveBeenCalledTimes(1);
});

test('pending feed deletion shows affected scripts as text and aborts on navigation', async () => {
  const script = { id: 'daily', name: 'Daily headlines' };
  const feed = makeFeed({ used_by: [script] });
  const response = deferred<void>();
  vi.mocked(list).mockResolvedValue([feed]);
  vi.mocked(remove).mockReturnValue(response.promise);
  const { user } = renderApp('/feeds');
  await user.click(
    await screen.findByRole('button', { name: `Delete ${feed.name}` })
  );
  const dialog = await screen.findByRole('dialog', {
    name: `Delete “${feed.name}”?`,
  });
  const confirmation = within(dialog);
  expect(confirmation.getByRole('link', { name: script.name })).toHaveAttribute(
    'href',
    '/scripts/daily'
  );
  const confirm = confirmation.getByRole('button', { name: 'Delete' });
  await user.click(confirm);
  flush();

  await expectPendingDialog(dialog, confirm, user);
  expect(confirmation.getByText(script.name)).toBeVisible();
  expect(confirmation.queryByRole('link')).not.toBeInTheDocument();
  await user.click(confirm);
  expect(remove).toHaveBeenCalledTimes(1);
  const signal = vi.mocked(remove).mock.calls[0]?.[1];
  expect(signal?.aborted).toBe(false);

  await navigateHome();
  expect(signal?.aborted).toBe(true);
  expect(dialog).not.toBeInTheDocument();
  response.resolve(undefined);
  await response.promise;
  flush();
  expect(screen.queryByText('Feed deleted.')).not.toBeInTheDocument();
  expect(list).toHaveBeenCalledTimes(1);
});

test('offers a way back from the empty failed-filter state', async () => {
  const script = makeScript();
  vi.mocked(listScripts).mockResolvedValue([script]);
  const { user } = renderApp('/');
  expect(await screen.findByRole('link', { name: script.name })).toBeVisible();

  await user.click(screen.getByRole('button', { name: /^Failed/ }));
  const scripts = within(screen.getByRole('region', { name: 'Scripts' }));
  expect(await scripts.findByText('No failed scripts')).toBeVisible();
  expect(scripts.queryByRole('link', { name: script.name })).toBeNull();
  await user.click(scripts.getByRole('button', { name: 'Show all scripts' }));
  expect(await scripts.findByRole('link', { name: script.name })).toBeVisible();
  expect(scripts.getByRole('button', { name: /^All/ })).toHaveAttribute(
    'aria-pressed',
    'true'
  );
});
