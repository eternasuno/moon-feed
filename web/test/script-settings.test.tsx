import { fireEvent, screen, waitFor, within } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { update } from '../src/api/scripts';
import { findEditor } from './editor';
import { makeScriptDetail, mockScriptDetail } from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail({ status: 'paused', feed_ids: [] });
const button = (name: string) => screen.getByRole('button', { name });
const tab = (name: string) => screen.getByRole('tab', { name });
const interval = () => screen.getByRole('spinbutton', { name: 'Run interval' });
const scheduled = () => screen.getByRole('switch', { name: 'Scheduled runs' });

beforeEach(() => mockScriptDetail(detail));

const open = async () => {
  const { user } = renderApp(`/scripts/${detail.id}`);
  await findEditor();
  expect(tab('Preview')).toHaveAttribute('aria-selected', 'true');
  return user;
};

test('saves the title bar schedule and settings edits across tab changes', async () => {
  const user = await open();
  expect(scheduled()).toBeVisible();
  expect(scheduled()).not.toBeChecked();
  await user.click(scheduled());
  expect(screen.getByText('Unsaved changes')).toBeVisible();
  await user.click(tab('Settings'));
  expect(scheduled()).toBeChecked();
  const input = interval();
  await user.clear(input);
  await user.type(input, '90');
  await user.click(tab('Preview'));
  expect(input).toBeInTheDocument();
  expect(input).not.toBeVisible();
  await user.click(tab('Settings'));
  expect(interval()).toHaveValue(90);
  await user.click(tab('Preview'));
  expect(scheduled()).toBeChecked();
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
  const user = await open();
  await user.click(button('Save'));
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Invalid interval'
  );
  expect(tab('Settings')).toHaveAttribute('aria-selected', 'true');
  expect(interval()).toHaveFocus();
});

test('a name error keeps Settings selected and focuses the name without losing edits', async () => {
  vi.mocked(update).mockRejectedValueOnce(
    new ApiError('validation', 'Duplicate name', 422, 'name')
  );
  const user = await open();
  await user.click(tab('Settings'));
  await user.clear(interval());
  await user.type(interval(), '90');
  await user.click(scheduled());
  fireEvent.keyDown(scheduled(), { key: 's', ctrlKey: true });
  expect(await screen.findByRole('alert')).toHaveTextContent('Duplicate name');
  expect(tab('Settings')).toHaveAttribute('aria-selected', 'true');
  expect(screen.getByRole('textbox', { name: 'Script name' })).toHaveFocus();
  expect(interval()).toHaveValue(90);
  expect(scheduled()).toBeChecked();
});

test('a status error focuses Scheduled runs without leaving Preview', async () => {
  vi.mocked(update).mockRejectedValueOnce(
    new ApiError('validation', 'Invalid status', 422, 'status')
  );
  const user = await open();
  await user.click(scheduled());
  await user.click(button('Save'));
  expect(await screen.findByRole('alert')).toHaveTextContent('Invalid status');
  expect(tab('Preview')).toHaveAttribute('aria-selected', 'true');
  expect(scheduled()).toHaveFocus();
  expect(scheduled()).toBeChecked();
});

test.each(['ctrlKey', 'metaKey'])(
  '%s+S saves in settings and skips the delete confirmation',
  async (modifier) => {
    const user = await open();
    await user.click(tab('Settings'));
    await user.clear(interval());
    await user.type(interval(), '90');
    const shortcut = { key: 's', [modifier]: true };
    fireEvent.keyDown(interval(), shortcut);
    await screen.findByText('Script saved.');
    expect(tab('Settings')).toHaveAttribute('aria-selected', 'true');
    expect(update).toHaveBeenCalledTimes(1);
    await user.click(button('Delete script'));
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
