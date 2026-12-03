import { screen, within } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import * as scripts from '../src/api/scripts';
import { makeScriptDetail } from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail();
const route = `/scripts/${detail.id}`;

beforeEach(() => {
  vi.mocked(scripts.get).mockResolvedValue(detail);
  vi.mocked(scripts.update).mockImplementation(async (_id, patch) => ({
    ...detail,
    ...patch,
  }));
});

test('switches a script back to the global interval', async () => {
  const { user } = renderApp(route);
  const interval = await screen.findByRole('spinbutton', {
    name: 'Run interval',
  });
  expect(interval).toHaveValue(detail.interval_min);
  await user.click(
    screen.getByRole('checkbox', { name: 'Use the global setting (60 min)' })
  );
  expect(interval).not.toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Save' }));

  expect(await screen.findByText('Script saved.')).toBeVisible();
  expect(scripts.update).toHaveBeenCalledExactlyOnceWith(
    detail.id,
    expect.objectContaining({ interval_min: null }),
    expect.any(AbortSignal)
  );
});

test('opens script documentation in a dialog and copies the raw Markdown', async () => {
  const markdown = '# Lua API\n\nUse `ctx.log`.';
  vi.mocked(scripts.getScriptDocs).mockResolvedValue(markdown);
  const { user } = renderApp(route);
  const opener = await screen.findByRole('button', {
    name: 'Script documentation',
  });
  expect(scripts.getScriptDocs).not.toHaveBeenCalled();
  await user.click(opener);

  const dialog = within(
    await screen.findByRole('dialog', { name: 'Script documentation' })
  );
  expect(await dialog.findByRole('heading', { name: 'Lua API' })).toBeVisible();
  expect(dialog.getByText('ctx.log', { selector: 'code' })).toBeVisible();
  await user.click(dialog.getByRole('button', { name: 'Copy Markdown' }));
  expect(await navigator.clipboard.readText()).toBe(markdown);
  await user.click(dialog.getAllByRole('button', { name: 'Close' })[0]);
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
});
