import { fireEvent, screen, waitFor, within } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError, getSettings } from '../src/api/client';
import * as scripts from '../src/api/scripts';
import {
  makeRun,
  makeScriptDetail,
  makeSettings,
  mockScriptDetail,
} from './fixtures';
import { cleanupApp, renderApp } from './render';

const detail = makeScriptDetail();
const route = `/scripts/${detail.id}`;

beforeEach(() => {
  mockScriptDetail(detail);
});

const globalSwitch = (label: string) =>
  screen.getByRole('switch', { name: `Use global default for ${label}` });

const expectInheritedLimit = (label: string, globalValue: number) => {
  const input = screen.getByRole('spinbutton', { name: label });
  expect(input).toBeVisible();
  expect(input).toBeDisabled();
  expect(input).toHaveValue(globalValue);
  expect(globalSwitch(label)).toBeChecked();

  return input;
};

test('resets a script interval to the global default', async () => {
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
  expect(globalSwitch('Run interval')).not.toBeChecked();
  await user.click(globalSwitch('Run interval'));
  expectInheritedLimit('Run interval', globalInterval);
  await user.click(screen.getByRole('button', { name: 'Save' }));

  expect(await screen.findByText('Script saved.')).toBeVisible();
  expect(scripts.update).toHaveBeenCalledExactlyOnceWith(
    detail.id,
    expect.objectContaining({ interval_min: null }),
    expect.any(AbortSignal)
  );
});

test('loads script documentation on open and closes the dialog', async () => {
  vi.mocked(scripts.getScriptDocs).mockResolvedValue('# Lua API');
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
  expect(scripts.getScriptDocs).toHaveBeenCalledExactlyOnceWith(
    expect.any(AbortSignal)
  );
  expect(dialog.getByRole('button', { name: 'Copy Markdown' })).toBeVisible();
  await user.click(dialog.getAllByRole('button', { name: 'Close' })[0]);
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
});

test('copies the shown logs and offers no copy without logs', async () => {
  renderApp(route);
  const copy = await screen.findByRole('button', {
    name: 'Copy Latest real-run logs',
  });
  const glyph = () => copy.querySelector('path')?.getAttribute('d');
  const copyGlyph = glyph();
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  try {
    fireEvent.click(copy);
    await vi.advanceTimersByTimeAsync(0);
    expect(screen.getByText('Copied to the clipboard.')).toBeVisible();
    expect(glyph()).not.toBe(copyGlyph);
    expect(copy.querySelector('svg')).toHaveClass('text-success');
    await vi.advanceTimersByTimeAsync(2000);
    expect(glyph()).toBe(copyGlyph);
    expect(copy.querySelector('svg')).not.toHaveClass('text-success');
  } finally {
    vi.useRealTimers();
  }
  expect(await navigator.clipboard.readText()).toBe(
    detail.last_logs.join('\n')
  );
  cleanupApp();

  mockScriptDetail({ ...detail, last_logs: [] });
  renderApp(route);
  expect(await screen.findByText('No logs')).toBeVisible();
  expect(
    screen.queryByRole('button', { name: 'Copy Latest real-run logs' })
  ).not.toBeInTheDocument();
});

test('requires confirmation before deleting a script', async () => {
  vi.mocked(scripts.remove).mockResolvedValue(undefined);
  localStorage.setItem(`moonfeed.draft.${detail.id}`, '-- unsaved Lua');
  const { user } = renderApp(route);
  await screen.findByText('Unsaved changes');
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
  const confirmation = await screen.findByRole('dialog', {
    name: `Delete “${detail.name}”?`,
  });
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

test('shows the most recent run error in Preview', async () => {
  const error = 'Feed timed out';
  vi.mocked(scripts.get).mockResolvedValue(
    makeScriptDetail({
      last_run: makeRun({ status: 'failed', error, item_count: null }),
    })
  );
  renderApp(route);

  const preview = within(
    await screen.findByRole('tabpanel', { name: 'Preview' })
  );
  expect(preview.getByText(error)).toBeVisible();
  expect(preview.getByText('Last error')).toBeVisible();
});

test.each([
  {
    field: 'timeout_sec',
    label: 'Run timeout',
    value: 720,
    override: 90,
  },
  {
    field: 'memory_mib',
    label: 'Memory limit',
    value: 256,
    override: 64,
  },
  {
    field: 'cache_mib',
    label: 'Cache limit',
    value: 200,
    override: 25,
  },
])(
  'can override and follow the global $label',
  async ({ field, label, value, override }) => {
    vi.mocked(getSettings).mockResolvedValue({
      ...makeSettings(),
      [`default_${field}`]: value,
    });
    const { user } = renderApp(route);
    await user.click(await screen.findByRole('tab', { name: 'Settings' }));
    const input = expectInheritedLimit(label, value);
    await user.click(globalSwitch(label));
    expect(input).toBeEnabled();
    expect(input).toHaveValue(value);
    await user.clear(input);
    await user.type(input, String(override));
    expect(input).toHaveValue(override);
    fireEvent.keyDown(input, { key: 's', ctrlKey: true });

    expect(await screen.findByText('Script saved.')).toBeVisible();
    expect(scripts.update).toHaveBeenNthCalledWith(
      1,
      detail.id,
      expect.objectContaining({ [field]: override }),
      expect.any(AbortSignal)
    );
    expect(globalSwitch(label)).not.toBeChecked();
    await user.click(globalSwitch(label));
    expectInheritedLimit(label, value);
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(scripts.update).toHaveBeenNthCalledWith(
      2,
      detail.id,
      expect.objectContaining({ [field]: null }),
      expect.any(AbortSignal)
    );
  }
);

test('blocks save from Preview when the cache limit is out of range', async () => {
  const { user } = renderApp(route);
  const settings = await screen.findByRole('tab', { name: 'Settings' });
  const preview = screen.getByRole('tab', { name: 'Preview' });
  await user.click(settings);
  await user.click(globalSwitch('Cache limit'));
  const cache = screen.getByRole('spinbutton', { name: 'Cache limit' });
  await user.clear(cache);
  await user.type(cache, '2048');
  await user.click(preview);
  expect(preview).toHaveAttribute('aria-selected', 'true');
  await user.click(screen.getByRole('button', { name: 'Save' }));

  expect(settings).toHaveAttribute('aria-selected', 'true');
  expect(cache).toHaveFocus();
  const limit = screen.getByRole('spinbutton', { name: 'Cache limit' });
  expect(limit).toHaveValue(2048);
  expect(limit).toBeInvalid();
  expect(scripts.update).not.toHaveBeenCalled();
});

test.each(['Run timeout', 'Memory limit'])(
  'an invalid %s selects Settings and blocks the trial',
  async (label) => {
    const { user } = renderApp(route);
    const settings = await screen.findByRole('tab', { name: 'Settings' });
    await user.click(settings);
    await user.click(globalSwitch(label));
    const input = screen.getByRole('spinbutton', { name: label });
    await user.clear(input);
    await user.type(input, '0');
    await user.click(screen.getByRole('tab', { name: 'Preview' }));
    await user.click(screen.getByRole('button', { name: 'Trial run' }));
    expect(settings).toHaveAttribute('aria-selected', 'true');
    expect(input).toBeInvalid();
    expect(input).toHaveFocus();
    expect(scripts.trial).not.toHaveBeenCalled();
  }
);

test('a trial timeout error selects Settings and focuses the override', async () => {
  vi.mocked(scripts.get).mockResolvedValue({ ...detail, timeout_sec: 90 });
  vi.mocked(scripts.trial).mockRejectedValueOnce(
    new ApiError('validation', 'Invalid timeout', 422, 'timeout_sec')
  );
  const { user } = renderApp(route);
  await user.click(await screen.findByRole('button', { name: 'Trial run' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Invalid timeout');
  expect(
    screen.getByRole('tab', { name: 'Settings', selected: true })
  ).toBeVisible();
  const input = screen.getByRole('spinbutton', { name: 'Run timeout' });
  expect(input).toHaveValue(90);
  expect(input).toHaveFocus();
});

test('clears a server timeout error when resetting to the global default', async () => {
  const message = 'The requested timeout is unavailable';
  vi.mocked(scripts.get).mockResolvedValue({ ...detail, timeout_sec: 90 });
  vi.mocked(scripts.update).mockRejectedValueOnce(
    new ApiError('validation', message, 422, 'timeout_sec')
  );
  const { user } = renderApp(route);
  await user.click(await screen.findByRole('tab', { name: 'Settings' }));
  const timeout = screen.getByRole('spinbutton', { name: 'Run timeout' });
  expect(timeout).toHaveValue(90);
  await user.click(screen.getByRole('tab', { name: 'Preview' }));
  await user.click(screen.getByRole('button', { name: 'Save' }));

  expect(await screen.findByRole('alert')).toHaveTextContent(message);
  expect(timeout).toHaveAttribute('aria-invalid', 'true');
  await user.click(globalSwitch('Run timeout'));

  expectInheritedLimit('Run timeout', makeSettings().default_timeout_sec);
  expect(timeout).not.toHaveAttribute('aria-invalid');
  expect(screen.queryByText(message, { exact: false })).not.toBeInTheDocument();
});
