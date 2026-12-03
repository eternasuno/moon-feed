import { screen, waitFor } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError, getSettings, updateSettings } from '../src/api/client';
import type { Settings, SettingsUpdate } from '../src/api/types';
import { deferred, makeSettings } from './fixtures';
import { renderApp } from './render';

test('prefills the scheduling defaults, fetching, and LLM limits', async () => {
  renderApp('/settings');
  expect(
    await screen.findByRole('heading', { name: 'Scheduling and defaults' })
  ).toBeVisible();

  const numberFields = [
    ['Default run interval', 60],
    ['Default maximum items', 20],
    ['Concurrent workers', 2],
    ['Default run timeout', 600],
    ['Default memory limit', 128],
    ['Default cache limit', 100],
    ['LLM request timeout', 120],
    ['Daily token limit', 0],
  ] as const;
  expect(screen.getAllByRole('spinbutton')).toHaveLength(numberFields.length);
  for (const [name, value] of numberFields) {
    expect(screen.getByRole('spinbutton', { name })).toHaveValue(value);
  }

  expect(screen.getByRole('textbox', { name: 'User agent' })).toHaveValue(
    'Moonfeed/test'
  );
});

test('saves all settings and displays the server response', async () => {
  const saved = makeSettings();
  saved.concurrency = 4;
  saved.user_agent = 'Moonfeed/accepted';
  vi.mocked(updateSettings).mockResolvedValue(saved);
  const { user } = renderApp('/settings');
  const workers = await screen.findByRole('spinbutton', {
    name: 'Concurrent workers',
  });
  const agent = screen.getByRole('textbox', { name: 'User agent' });
  await user.clear(workers);
  await user.type(workers, '3');
  await user.clear(agent);
  await user.type(agent, 'Moonfeed/custom');
  await user.click(screen.getByRole('button', { name: 'Save settings' }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(updateSettings).toHaveBeenCalledExactlyOnceWith(
    submittedSettings,
    expect.any(AbortSignal)
  );
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual(
    submittedSettings
  );
  expect(
    screen.getByRole('spinbutton', { name: 'Concurrent workers' })
  ).toHaveValue(4);
  expect(screen.getByRole('textbox', { name: 'User agent' })).toHaveValue(
    'Moonfeed/accepted'
  );
});

const submittedSettings: SettingsUpdate = {
  ...makeSettings(),
  concurrency: 3,
  user_agent: 'Moonfeed/custom',
  browserless_token: null,
  llm_api_key: null,
};

test('sets the Browserless endpoint and token', async () => {
  vi.mocked(updateSettings).mockResolvedValue({
    ...makeSettings(),
    browserless_endpoint: 'https://chrome.example',
    browserless_token: '••••3456',
  });
  const { user } = renderApp('/settings');
  const endpoint = await screen.findByRole('textbox', { name: 'Endpoint' });
  expect(screen.getByLabelText('Token')).toHaveAccessibleDescription(
    'Not set.'
  );
  expect(
    screen.queryByRole('checkbox', { name: 'Clear the saved token' })
  ).not.toBeInTheDocument();

  await user.type(endpoint, ' https://chrome.example ');
  await user.type(screen.getByLabelText('Token'), 'token-123456');
  await user.click(screen.getByRole('button', { name: 'Save settings' }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual({
    ...makeSettings(),
    browserless_endpoint: 'https://chrome.example',
    browserless_token: 'token-123456',
    llm_api_key: null,
  });
  expect(screen.getByLabelText('Token')).toHaveValue('');
  expect(screen.getByLabelText('Token')).toHaveAccessibleDescription(
    'Set (••••3456); leave empty to keep it.'
  );
});

test('clears a saved Browserless token', async () => {
  vi.mocked(getSettings).mockResolvedValue({
    ...makeSettings(),
    browserless_token: '••••3456',
  });
  vi.mocked(updateSettings).mockResolvedValue(makeSettings());
  const { user } = renderApp('/settings');
  await user.click(
    await screen.findByRole('checkbox', { name: 'Clear the saved token' })
  );
  await user.click(screen.getByRole('button', { name: 'Save settings' }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual({
    ...makeSettings(),
    browserless_token: '',
    llm_api_key: null,
  });
});

test('clears the field validation error after input', async () => {
  vi.mocked(updateSettings).mockRejectedValue(
    new ApiError(
      'validation',
      'must be at least 15',
      400,
      'default_interval_min'
    )
  );
  const { user } = renderApp('/settings');
  await user.click(
    await screen.findByRole('button', { name: 'Save settings' })
  );

  const message = 'Check the information you entered. must be at least 15';
  const interval = screen.getByRole('spinbutton', {
    name: 'Default run interval',
  });
  expect(await screen.findByText(message)).toBeVisible();
  expect(interval).toHaveAttribute('aria-invalid', 'true');
  expect(interval).toHaveAccessibleDescription(`min ${message}`);

  await user.type(screen.getByRole('textbox', { name: 'User agent' }), '2');

  expect(interval).not.toHaveAttribute('aria-invalid');
  expect(screen.queryByText(message)).not.toBeInTheDocument();
});

test('settings shows a server alert when saving fails', async () => {
  vi.mocked(updateSettings).mockRejectedValue(
    new ApiError('internal', 'x', 500)
  );
  const { user } = renderApp('/settings');
  await user.click(
    await screen.findByRole('button', { name: 'Save settings' })
  );

  expect(await screen.findByRole('alert')).toHaveTextContent(
    'A server error occurred.'
  );
});

test('disables the save button and fields while saving', async () => {
  const response = deferred<Settings>();
  vi.mocked(updateSettings).mockReturnValue(response.promise);
  const { user } = renderApp('/settings');
  await user.click(
    await screen.findByRole('button', { name: 'Save settings' })
  );

  try {
    expect(
      await screen.findByRole('button', { name: 'Saving…' })
    ).toBeDisabled();
    const fields = [
      ...screen.getAllByRole('spinbutton'),
      screen.getByRole('textbox', { name: 'User agent' }),
    ];
    expect(fields).toHaveLength(9);
    for (const field of fields) {
      expect(field).toBeDisabled();
    }
  } finally {
    response.resolve(makeSettings());
  }

  await waitFor(() => {
    expect(screen.getByRole('button', { name: 'Save settings' })).toBeEnabled();
  });
  expect(screen.getByRole('textbox', { name: 'User agent' })).toBeEnabled();
});

test('settings shows a load failure and recovers on retry', async () => {
  vi.mocked(getSettings).mockRejectedValueOnce(
    new ApiError('internal', 'x', 500)
  );
  const { user } = renderApp('/settings');

  expect(await screen.findByText('Could not load')).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'Retry' }));

  expect(
    await screen.findByRole('textbox', { name: 'User agent' })
  ).toHaveValue('Moonfeed/test');
  expect(screen.queryByText('Could not load')).not.toBeInTheDocument();
  expect(getSettings).toHaveBeenCalledTimes(2);
});

test('saves LLM settings and keeps or clears the API key', async () => {
  vi.mocked(getSettings).mockResolvedValue({
    ...makeSettings(),
    llm_api_key: '••••wxyz',
  });
  vi.mocked(updateSettings).mockResolvedValue(makeSettings());
  const { user } = renderApp('/settings');
  const baseURL = await screen.findByRole('textbox', { name: 'Base URL' });
  expect(screen.getByLabelText('API key')).toHaveAccessibleDescription(
    'Set (••••wxyz); leave empty to keep it.'
  );

  await user.type(baseURL, 'https://llm.example/v1');
  await user.type(screen.getByRole('textbox', { name: 'Default model' }), 'm1');
  const limit = screen.getByRole('spinbutton', { name: 'Daily token limit' });
  await user.clear(limit);
  await user.type(limit, '50000');
  await user.click(screen.getByRole('button', { name: 'Save settings' }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual({
    ...makeSettings(),
    browserless_token: null,
    llm_base_url: 'https://llm.example/v1',
    llm_api_key: null,
    llm_model: 'm1',
    llm_daily_token_limit: 50000,
  });
});
