import { fireEvent, screen, waitFor, within } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { update } from '../src/api/scripts';
import { findEditor } from './editor';
import { makeScriptDetail, mockScriptDetail } from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail({ status: 'paused', feed_ids: [] });
const button = (name: string) => screen.getByRole('button', { name });
const drawer = () => screen.getByRole('dialog', { name: 'Script settings' });
const scheduled = () => screen.getByRole('switch', { name: 'Scheduled runs' });

beforeEach(() => mockScriptDetail(detail));

const open = async (action = 'Settings') => {
  const { user } = renderApp(`/scripts/${detail.id}`);
  await findEditor();
  await user.click(button(action));
  expect(drawer()).toHaveAttribute('open');
  return user;
};

test('the paused notice opens settings at Scheduled runs', async () => {
  await open('Open settings');
  expect(scheduled()).toHaveFocus();
  expect(scheduled()).not.toBeChecked();
});

test('Done and Close preserve drawer edits until the header saves them', async () => {
  const user = await open();
  const sheet = drawer();
  await user.click(scheduled());
  await user.click(button('Done'));
  expect(sheet).not.toHaveAttribute('open');
  await user.click(button('Settings'));
  expect(scheduled()).toBeChecked();
  const interval = screen.getByRole('spinbutton', { name: 'Run interval' });
  await user.clear(interval);
  await user.type(interval, '90');
  await user.click(button('Close settings'));
  expect(sheet).not.toHaveAttribute('open');
  expect(update).not.toHaveBeenCalled();
  await user.click(button('Save'));
  await screen.findByText('Script saved.');
  expect(vi.mocked(update).mock.calls[0]?.[1]).toMatchObject({
    status: 'active',
    interval_min: 90,
  });
});

test('a server limit error opens settings and focuses the field', async () => {
  vi.mocked(update).mockRejectedValueOnce(
    new ApiError('validation', 'Invalid interval', 422, 'interval_min')
  );
  const { user } = renderApp(`/scripts/${detail.id}`);
  await findEditor();
  await user.click(button('Save'));
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Invalid interval'
  );
  expect(drawer()).toHaveAttribute('open');
  expect(
    screen.getByRole('spinbutton', { name: 'Run interval' })
  ).toHaveFocus();
});

test('a name error closes settings and focuses the header without losing edits', async () => {
  vi.mocked(update).mockRejectedValueOnce(
    new ApiError('validation', 'Duplicate name', 422, 'name')
  );
  const user = await open();
  const sheet = drawer();
  await user.click(scheduled());
  fireEvent.keyDown(scheduled(), { key: 's', ctrlKey: true });
  expect(await screen.findByRole('alert')).toHaveTextContent('Duplicate name');
  expect(sheet).not.toHaveAttribute('open');
  expect(screen.getByRole('textbox', { name: 'Script name' })).toHaveFocus();
  await user.click(button('Settings'));
  expect(scheduled()).toBeChecked();
});

test.each(['ctrlKey', 'metaKey'])(
  '%s+S saves in settings and skips the delete confirmation',
  async (modifier) => {
    const user = await open();
    await user.click(scheduled());
    const shortcut = { key: 's', [modifier]: true };
    fireEvent.keyDown(scheduled(), shortcut);
    await screen.findByText('Script saved.');
    expect(drawer()).toHaveAttribute('open');
    expect(update).toHaveBeenCalledTimes(1);
    await user.click(
      within(drawer()).getByRole('button', { name: 'Delete script' })
    );
    const confirm = screen.getByRole('dialog', {
      name: `Delete “${detail.name}”?`,
    });
    expect(confirm).toHaveAttribute('open');
    const cancel = within(confirm).getByRole('button', { name: 'Cancel' });
    await waitFor(() => expect(cancel).toHaveFocus());
    fireEvent.keyDown(cancel, shortcut);
    await user.click(cancel);
    expect(confirm).not.toHaveAttribute('open');
    expect(update).toHaveBeenCalledTimes(1);
  }
);
