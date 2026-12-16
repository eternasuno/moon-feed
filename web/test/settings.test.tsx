import { screen, waitFor, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError, getSettings, updateSettings } from '../src/api/client';
import type { Settings, SettingsUpdate } from '../src/api/types';
import { deferred, makeSettings, unchangedSettings } from './fixtures';
import { renderApp } from './render';

test('prefills the scheduling defaults, fetching, and LLM limits', async () => {
  renderApp('/settings');
  const scheduling = await screen.findByRole('region', {
    name: 'Scheduling and defaults',
  });
  expect(scheduling).toBeVisible();

  const numberFields = [
    ['Default run interval', 60],
    ['Default maximum items', 20],
    ['Concurrent workers', 2],
    ['Default run timeout', 600],
    ['Default memory limit', 128],
    ['Default cache limit', 100],
  ] as const;
  const defaults = within(scheduling);
  expect(defaults.getAllByRole('spinbutton')).toHaveLength(numberFields.length);
  for (const [name, value] of numberFields) {
    expect(defaults.getByRole('spinbutton', { name })).toHaveValue(value);
  }

  const fetching = within(screen.getByRole('region', { name: 'Fetching' }));
  expect(fetching.getByRole('textbox', { name: 'User agent' })).toHaveValue(
    'Moonfeed/test'
  );
  expect(fetching.getByRole('textbox', { name: 'Endpoint' })).toHaveValue('');
  const llm = within(screen.getByRole('region', { name: 'LLM' }));
  expect(llm.getAllByRole('spinbutton')).toHaveLength(2);
  expect(
    llm.getByRole('spinbutton', { name: 'LLM request timeout' })
  ).toHaveValue(120);
  expect(
    llm.getByRole('spinbutton', { name: 'Daily token limit' })
  ).toHaveValue(0);
});

test('the Sections button focuses the LLM heading without changing the URL', async () => {
  const { user } = renderApp('/settings');
  const nav = await screen.findByRole('navigation', { name: 'Sections' });
  const buttons = within(nav).getAllByRole('button');
  expect(buttons.map((button) => button.textContent)).toStrictEqual([
    'Scheduling and defaults',
    'Fetching',
    'LLM',
    'Decision',
    'Output authentication',
  ]);
  const url = window.location.href;
  const llm = screen.getByRole('region', { name: 'LLM' });
  const scroll = vi.spyOn(llm, 'scrollIntoView');
  await user.click(within(nav).getByRole('button', { name: 'LLM' }));

  expect(scroll).toHaveBeenCalled();
  expect(within(llm).getByRole('heading', { name: 'LLM' })).toHaveFocus();
  expect(within(nav).getByRole('button', { name: 'LLM' })).toHaveAttribute(
    'aria-current',
    'true'
  );
  expect(
    within(nav).getByRole('button', { name: 'Scheduling and defaults' })
  ).not.toHaveAttribute('aria-current');
  expect(window.location.href).toBe(url);

  const fetching = screen.getByRole('region', { name: 'Fetching' });
  vi.spyOn(fetching, 'scrollIntoView');
  within(nav).getByRole('button', { name: 'Fetching' }).focus();
  await user.keyboard('{Enter}');

  expect(
    within(fetching).getByRole('heading', { name: 'Fetching' })
  ).toHaveFocus();
  expect(window.location.href).toBe(url);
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
  await user.clear(workers);
  await user.type(workers, '3');
  const fetching = within(screen.getByRole('region', { name: 'Fetching' }));
  const agent = fetching.getByRole('textbox', { name: 'User agent' });
  await user.clear(agent);
  await user.type(agent, 'Moonfeed/custom');
  expect(workers).toHaveValue(3);
  expect(agent).toHaveValue('Moonfeed/custom');
  await user.click(screen.getByRole('button', { name: /^Save settings/ }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(updateSettings).toHaveBeenCalledExactlyOnceWith(
    submittedSettings,
    expect.any(AbortSignal)
  );
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual(
    submittedSettings
  );
  expect(screen.getByRole('textbox', { name: 'User agent' })).toHaveValue(
    'Moonfeed/accepted'
  );
  const scheduling = within(
    screen.getByRole('region', { name: 'Scheduling and defaults' })
  );
  expect(
    scheduling.getByRole('spinbutton', { name: 'Concurrent workers' })
  ).toHaveValue(4);
});

const unchanged = unchangedSettings(makeSettings());

const submittedSettings: SettingsUpdate = {
  ...unchanged,
  concurrency: 3,
  user_agent: 'Moonfeed/custom',
};

test('sets the Browserless endpoint and token', async () => {
  vi.mocked(updateSettings).mockResolvedValue({
    ...makeSettings(),
    browserless_endpoint: 'https://chrome.example',
    browserless_token: '••••3456',
  });
  const { user } = renderApp('/settings');
  const fetching = within(
    await screen.findByRole('region', { name: 'Fetching' })
  );
  expect(screen.getByText('Saved')).toBeVisible();
  const endpoint = fetching.getByRole('textbox', { name: 'Endpoint' });
  expect(screen.getByLabelText('Token')).not.toHaveAttribute('placeholder');
  expect(
    screen.queryByRole('button', { name: 'Delete token' })
  ).not.toBeInTheDocument();

  await user.type(endpoint, ' https://chrome.example ');
  await user.type(screen.getByLabelText('Token'), 'token-123456');
  expect(screen.getByText('Unsaved changes')).toBeVisible();
  await user.click(screen.getByRole('button', { name: /^Save settings/ }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(screen.getByText('Saved')).toBeVisible();
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual({
    ...unchanged,
    browserless_endpoint: 'https://chrome.example',
    browserless_token: 'token-123456',
  });
  expect(screen.getByLabelText('Token')).toHaveValue('');
  expect(screen.getByLabelText('Token')).toHaveAttribute(
    'placeholder',
    'Leave empty to keep the saved token'
  );
  expect(screen.getByRole('button', { name: 'Delete token' })).toBeVisible();
});

test('deletes a saved Browserless token from the section footer', async () => {
  vi.mocked(getSettings).mockResolvedValue({
    ...makeSettings(),
    browserless_token: '••••3456',
  });
  vi.mocked(updateSettings).mockResolvedValue(makeSettings());
  const { user } = renderApp('/settings');
  const fetching = within(
    await screen.findByRole('region', { name: 'Fetching' })
  );
  await user.click(fetching.getByRole('button', { name: 'Delete token' }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual({
    ...unchanged,
    browserless_token: '',
  });
  expect(
    screen.queryByRole('button', { name: 'Delete token' })
  ).not.toBeInTheDocument();
  expect(screen.getByLabelText('Token')).not.toHaveAttribute('placeholder');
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
    await screen.findByRole('button', { name: /^Save settings/ })
  );

  const message = 'Check the information you entered. must be at least 15';
  expect(await screen.findByText(message)).toBeVisible();
  const interval = screen.getByRole('spinbutton', {
    name: 'Default run interval',
  });
  expect(interval).toHaveAttribute('aria-invalid', 'true');
  expect(interval).toHaveAccessibleDescription(`min 15–525,600 ${message}`);

  expect(interval).toHaveFocus();
  await user.type(interval, '2');

  expect(interval).not.toHaveAttribute('aria-invalid');
  expect(screen.queryByText(message)).not.toBeInTheDocument();
});

test('settings shows a server alert when saving fails', async () => {
  vi.mocked(updateSettings).mockRejectedValue(
    new ApiError('internal', 'x', 500)
  );
  const { user } = renderApp('/settings');
  await user.click(
    await screen.findByRole('button', { name: /^Save settings/ })
  );

  expect(await screen.findByRole('alert')).toHaveTextContent(
    'A server error occurred.'
  );
});

test('disables the save button and fields while saving', async () => {
  const response = deferred<Settings>();
  vi.mocked(updateSettings).mockReturnValue(response.promise);
  const { user } = renderApp('/settings');
  const save = await screen.findByRole('button', { name: /^Save settings/ });
  await user.click(save);

  try {
    await waitFor(() => expect(save).toBeDisabled());
    expect(save).toHaveTextContent('Saving…');
    const fields = [
      ...screen.getAllByRole('spinbutton'),
      screen.getByLabelText('User agent'),
    ];
    expect(fields).toHaveLength(9);
    for (const field of fields) {
      expect(field).toBeDisabled();
    }
  } finally {
    response.resolve(makeSettings());
  }

  await waitFor(() => {
    expect(
      screen.getByRole('button', { name: /^Save settings/ })
    ).toBeEnabled();
  });
  expect(screen.getByLabelText('User agent')).toBeEnabled();
});

test('settings shows a load failure and recovers on retry', async () => {
  vi.mocked(getSettings).mockRejectedValueOnce(
    new ApiError('internal', 'x', 500)
  );
  const { user } = renderApp('/settings');

  expect(await screen.findByRole('alert')).toHaveTextContent(
    'A server error occurred.'
  );
  await user.click(screen.getByRole('button', { name: 'Retry' }));

  expect(
    await screen.findByRole('textbox', { name: 'User agent' })
  ).toHaveValue('Moonfeed/test');
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  expect(getSettings).toHaveBeenCalledTimes(2);
});
