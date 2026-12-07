import { screen, waitFor, within } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { getSettings } from '../src/api/client';
import * as scripts from '../src/api/scripts';
import { makeRun, makeScriptDetail, makeSettings } from './fixtures';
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

const expectInheritedLimit = (label: string, value: number) => {
  const input = screen.getByRole('spinbutton', { name: label });
  expect(input).toBeVisible();
  expect(input).toBeDisabled();
  expect(input).toHaveValue(value);
};

test('switches a script back to the global interval', async () => {
  const globalInterval = 120;
  vi.mocked(getSettings).mockResolvedValue({
    ...makeSettings(),
    default_interval_min: globalInterval,
  });
  const { user } = renderApp(route);
  await user.click(await screen.findByRole('tab', { name: 'Settings' }));
  const interval = await screen.findByRole('spinbutton', {
    name: 'Run interval',
  });
  expect(interval).toBeEnabled();
  expect(interval).toHaveValue(detail.interval_min);
  await user.click(
    screen.getByRole('switch', { name: 'Run interval Use global default' })
  );
  expectInheritedLimit('Run interval', globalInterval);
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

test('requires confirmation before deleting a script', async () => {
  vi.mocked(scripts.remove).mockResolvedValue(undefined);
  localStorage.setItem(`moonfeed.draft.${detail.id}`, '-- unsaved Lua');
  const { user } = renderApp(route);
  await screen.findByText('Unsaved draft');
  await user.click(screen.getByRole('tab', { name: 'Settings' }));
  const button = screen.getByRole('button', { name: 'Delete script' });
  await user.click(button);
  const dialog = await screen.findByRole('dialog', {
    name: `Delete “${detail.name}”?`,
  });
  expect(dialog).toHaveTextContent(
    'This script and its RSS output will be deleted.'
  );
  await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
  await waitFor(() => {
    expect(
      screen.queryByRole('dialog', { name: `Delete “${detail.name}”?` })
    ).not.toBeInTheDocument();
  });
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
  expect(localStorage.getItem(`moonfeed.draft.${detail.id}`)).toBeNull();
});

test('pauses and resumes a script without replacing its unsaved settings', async () => {
  const { user } = renderApp(route);
  const pause = await screen.findByRole('button', { name: 'Pause script' });
  await user.click(screen.getByRole('tab', { name: 'Settings' }));
  const name = screen.getByRole('textbox', { name: 'Script name' });
  await user.type(name, ' draft');
  await user.click(pause);

  const resume = await screen.findByRole('button', { name: 'Resume script' });
  expect(screen.getByText('Paused', { exact: true })).toBeVisible();
  expect(screen.getByText('Succeeded', { exact: true })).toBeVisible();
  expect(name).toHaveValue(`${detail.name} draft`);
  expect(scripts.update).toHaveBeenNthCalledWith(
    1,
    detail.id,
    { status: 'paused' },
    expect.any(AbortSignal)
  );

  await user.click(resume);
  expect(
    await screen.findByRole('button', { name: 'Pause script' })
  ).toBeEnabled();
  expect(screen.queryByText('Paused', { exact: true })).not.toBeInTheDocument();
  expect(scripts.update).toHaveBeenNthCalledWith(
    2,
    detail.id,
    { status: 'active' },
    expect.any(AbortSignal)
  );
});

test('shows the most recent run error in the script header', async () => {
  const error = 'Feed timed out';
  vi.mocked(scripts.get).mockResolvedValue(
    makeScriptDetail({
      last_run: makeRun({ status: 'failed', error, item_count: null }),
    })
  );
  renderApp(route);

  expect(await screen.findByText(error)).toBeVisible();
  expect(screen.getByText('Last error')).toBeVisible();
});

test.each([
  {
    field: 'timeout_sec',
    label: 'Run timeout',
    value: 720,
    unit: 's',
    override: 90,
  },
  {
    field: 'memory_mib',
    label: 'Memory limit',
    value: 256,
    unit: 'MiB',
    override: 64,
  },
  {
    field: 'cache_mib',
    label: 'Cache limit',
    value: 200,
    unit: 'MiB',
    override: 25,
  },
])(
  'can override and follow the global $label',
  async ({ field, label, value, unit, override }) => {
    vi.mocked(getSettings).mockResolvedValue({
      ...makeSettings(),
      [`default_${field}`]: value,
    });
    const { user } = renderApp(route);
    await user.click(await screen.findByRole('tab', { name: 'Settings' }));
    const global = screen.getByRole('switch', {
      name: `${label} Use global default`,
    });
    expect(global).toHaveAccessibleDescription(new RegExp(`${value} ${unit}`));
    expect(global).toBeChecked();
    expectInheritedLimit(label, value);
    await user.click(global);
    const input = screen.getByRole('spinbutton', { name: label });
    expect(input).toBeEnabled();
    expect(input).toHaveValue(value);
    await user.clear(input);
    await user.type(input, String(override));
    await user.click(global);
    expectInheritedLimit(label, value);
    await user.click(global);
    const customInput = screen.getByRole('spinbutton', { name: label });
    expect(customInput).toBeEnabled();
    expect(customInput).toHaveValue(override);
    const save = screen.getByRole('button', { name: 'Save' });
    await user.click(save);

    expect(await screen.findByText('Script saved.')).toBeVisible();
    expect(scripts.update).toHaveBeenNthCalledWith(
      1,
      detail.id,
      expect.objectContaining({ [field]: override }),
      expect.any(AbortSignal)
    );
    await user.click(global);
    expectInheritedLimit(label, value);
    await user.click(save);
    expect(scripts.update).toHaveBeenNthCalledWith(
      2,
      detail.id,
      expect.objectContaining({ [field]: null }),
      expect.any(AbortSignal)
    );
  }
);
