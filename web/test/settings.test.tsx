import { screen, waitFor, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError, getSettings, updateSettings } from '../src/api/client';
import type { Settings, SettingsUpdate } from '../src/api/types';
import { deferred, makeSettings } from './fixtures';
import { renderApp } from './render';

const selectTab = async (
  user: ReturnType<typeof renderApp>['user'],
  name: string
) => {
  const tab = await screen.findByRole('tab', { name });
  await user.click(tab);
  expect(tab).toHaveAttribute('aria-selected', 'true');

  return within(screen.getByRole('tabpanel', { name }));
};

test('prefills the scheduling defaults, fetching, and LLM limits', async () => {
  const { user } = renderApp('/settings');
  const scheduling = await screen.findByRole('tabpanel', {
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

  const fetching = await selectTab(user, 'Fetching');
  expect(fetching.getByRole('textbox', { name: 'User agent' })).toHaveValue(
    'Moonfeed/test'
  );
  expect(fetching.getByRole('textbox', { name: 'Endpoint' })).toHaveValue('');
  const llm = await selectTab(user, 'LLM');
  expect(llm.getAllByRole('spinbutton')).toHaveLength(2);
  expect(
    llm.getByRole('spinbutton', { name: 'LLM request timeout' })
  ).toHaveValue(120);
  expect(
    llm.getByRole('spinbutton', { name: 'Daily token limit' })
  ).toHaveValue(0);
});

test('moves between settings tabs with the keyboard', async () => {
  const { user } = renderApp('/settings');
  const list = await screen.findByRole('tablist', { name: 'Settings' });
  const tabs = within(list).getAllByRole('tab');
  expect(tabs.map((tab) => tab.textContent)).toStrictEqual([
    'Scheduling and defaults',
    'Fetching',
    'LLM',
    'Decision',
    'Output authentication',
  ]);
  const expectSelected = (name: string) => {
    const tab = screen.getByRole('tab', { name });
    expect(tab).toHaveFocus();
    expect(tab).toHaveAttribute('aria-selected', 'true');
    expect(tabs.filter((other) => other.tabIndex === 0)).toStrictEqual([tab]);
    expect(screen.getByRole('tabpanel', { name })).toBeVisible();
  };

  tabs[0]?.focus();
  await user.keyboard('{ArrowRight}');
  expectSelected('Fetching');
  await user.keyboard('{End}');
  expectSelected('Output authentication');
  await user.keyboard('{ArrowRight}');
  expectSelected('Scheduling and defaults');
  await user.keyboard('{ArrowLeft}');
  expectSelected('Output authentication');
  await user.keyboard('{Home}');
  expectSelected('Scheduling and defaults');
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
  const fetching = await selectTab(user, 'Fetching');
  const agent = fetching.getByRole('textbox', { name: 'User agent' });
  await user.clear(agent);
  await user.type(agent, 'Moonfeed/custom');
  const schedulingTab = screen.getByRole('tab', {
    name: 'Scheduling and defaults',
  });
  await user.click(schedulingTab);
  expect(workers).toHaveValue(3);
  await selectTab(user, 'Fetching');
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
  const scheduling = await selectTab(user, 'Scheduling and defaults');
  expect(
    scheduling.getByRole('spinbutton', { name: 'Concurrent workers' })
  ).toHaveValue(4);
});

const unchangedSettings: SettingsUpdate = {
  ...makeSettings(),
  browserless_token: null,
  llm_api_key: null,
  decision_api_key: null,
  rss_auth_password: null,
};

const submittedSettings: SettingsUpdate = {
  ...unchangedSettings,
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
  const panel = await selectTab(user, 'Fetching');
  expect(panel.getByText('Saved')).toBeVisible();
  const endpoint = await screen.findByRole('textbox', { name: 'Endpoint' });
  expect(screen.getByLabelText('Token')).not.toHaveAttribute('placeholder');
  expect(
    screen.queryByRole('button', { name: 'Delete token' })
  ).not.toBeInTheDocument();

  await user.type(endpoint, ' https://chrome.example ');
  await user.type(screen.getByLabelText('Token'), 'token-123456');
  expect(panel.getByText('Unsaved changes')).toBeVisible();
  await user.click(screen.getByRole('button', { name: /^Save settings/ }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(
    within(screen.getByRole('tabpanel', { name: 'Fetching' })).getByText(
      'Saved'
    )
  ).toBeVisible();
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual({
    ...unchangedSettings,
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
  await selectTab(user, 'Fetching');
  await user.click(await screen.findByRole('button', { name: 'Delete token' }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual({
    ...unchangedSettings,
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
  await selectTab(user, 'Fetching');
  await user.click(
    await screen.findByRole('button', { name: /^Save settings/ })
  );

  const message = 'Check the information you entered. must be at least 15';
  await screen.findByText(message);
  expect(
    screen.getByRole('tab', { name: 'Scheduling and defaults' })
  ).toHaveAttribute('aria-selected', 'true');
  const interval = screen.getByRole('spinbutton', {
    name: 'Default run interval',
  });
  expect(await screen.findByText(message)).toBeVisible();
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
    const allPanels = screen.getAllByRole('tabpanel', { hidden: true });
    const fields = [
      ...allPanels.flatMap((panel) =>
        within(panel).queryAllByRole('spinbutton', { hidden: true })
      ),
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
  await selectTab(user, 'Fetching');

  expect(
    await screen.findByRole('textbox', { name: 'User agent' })
  ).toHaveValue('Moonfeed/test');
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  expect(getSettings).toHaveBeenCalledTimes(2);
});

test('saves LLM settings while retaining the API key', async () => {
  vi.mocked(getSettings).mockResolvedValue({
    ...makeSettings(),
    llm_api_key: '••••wxyz',
  });
  vi.mocked(updateSettings).mockResolvedValue(makeSettings());
  const { user } = renderApp('/settings');
  const llm = await selectTab(user, 'LLM');
  expect(llm.getByLabelText('API key')).toHaveValue('');
  const baseURL = llm.getByRole('textbox', { name: 'Base URL' });
  expect(llm.getByLabelText('API key')).toHaveAttribute(
    'placeholder',
    'Leave empty to keep the saved API key'
  );

  await user.type(baseURL, 'https://llm.example/v1');
  await user.type(screen.getByRole('textbox', { name: 'Default model' }), 'm1');
  const limit = screen.getByRole('spinbutton', { name: 'Daily token limit' });
  await user.clear(limit);
  await user.type(limit, '50000');
  await user.click(screen.getByRole('button', { name: /^Save settings/ }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual({
    ...unchangedSettings,
    llm_base_url: 'https://llm.example/v1',
    llm_model: 'm1',
    llm_daily_token_limit: 50000,
  });
});
