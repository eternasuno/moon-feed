import { screen, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { getSettings, updateSettings } from '../src/api/client';
import { readValidSettings } from '../src/pages/settings-data';
import { makeSettings, stubFetch, unchangedSettings } from './fixtures';
import { renderApp } from './render';

const maxInt64 = 9223372036854775807n;

const settingsClient =
  await vi.importActual<typeof import('../src/api/client')>(
    '../src/api/client'
  );

test.each([9007199254740993n, maxInt64])(
  'round-trips %s with escaped settings keys and strings',
  async (limit) => {
    const model = '"llm_daily_token_limit": 17, \\model';
    const settings = { ...makeSettings(), llm_model: model };
    const json = JSON.stringify(settings).replace(
      '"llm_daily_token_limit":0',
      `"llm_daily_token_\\u006cimit":${limit}`
    );
    const fetchMock = stubFetch().mockImplementation(
      async () =>
        new Response(json, { headers: { 'Content-Type': 'application/json' } })
    );

    const loaded = await settingsClient.getSettings();
    expect(loaded).toEqual({ ...settings, llm_daily_token_limit: limit });
    const update = { ...loaded, browserless_token: null, llm_api_key: null };
    expect(await settingsClient.updateSettings(update)).toEqual(loaded);
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/settings',
      expect.objectContaining({
        method: 'PUT',
        body: JSON.stringify({
          ...settings,
          browserless_token: null,
          llm_api_key: null,
        }).replace(
          '"llm_daily_token_limit":0',
          `"llm_daily_token_limit":${limit}`
        ),
      })
    );
  }
);

test('rejects a quoted token limit in the response', async () => {
  const json = JSON.stringify({
    ...makeSettings(),
    llm_daily_token_limit: '0017',
  });
  stubFetch().mockImplementation(
    async () =>
      new Response(json, { headers: { 'Content-Type': 'application/json' } })
  );
  await expect(settingsClient.getSettings()).rejects.toMatchObject({
    code: 'internal',
  });
});

const dailyLimitInput = () => {
  const input = screen.getByRole<HTMLInputElement>('spinbutton', {
    name: 'Daily token limit',
  });
  expect(input.step).toBe('0.1');
  input.step = 'any';
  return input;
};

test('rejects overflow and saves the largest representable K limit', async () => {
  const settings = { ...makeSettings(), llm_daily_token_limit: maxInt64 };
  vi.mocked(getSettings).mockResolvedValue(settings);
  vi.mocked(updateSettings).mockResolvedValue({ ...settings });
  const { user } = renderApp('/settings');
  await screen.findByRole('region', { name: 'LLM' });
  const limit = dailyLimitInput();
  const save = screen.getByRole('button', { name: /^Save settings/ });
  expect(limit.value).toBe('9223372036854775.8');

  await user.clear(limit);
  await user.type(limit, '9223372036854775.9');
  await user.click(save);
  expect(limit).toBeInvalid();
  expect(updateSettings).not.toHaveBeenCalled();

  await user.clear(limit);
  await user.type(limit, '9223372036854775.8');
  await user.click(save);
  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(updateSettings).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({ llm_daily_token_limit: 9223372036854775800n }),
    expect.any(AbortSignal)
  );
  expect(
    screen.getByRole<HTMLInputElement>('spinbutton', {
      name: 'Daily token limit',
    }).value
  ).toBe('9223372036854775.8');
});

test.each([
  ['0', 0],
  ['1.5', 1500],
  ['12', 12000],
  ['1.25', undefined],
  ['-1', undefined],
  ['abc', undefined],
  ['9223372036854775.9', undefined],
])('parses a daily limit of %s K as %s tokens', (value, expected) => {
  const form = document.createElement('form');
  const input = document.createElement('input');
  input.name = 'llm_daily_token_limit';
  input.value = value;
  form.append(input);

  const settings = readValidSettings(form, 'Invalid', [], null);
  expect(settings?.llm_daily_token_limit).toBe(expected);
  expect(input.validationMessage).toBe(expected === undefined ? 'Invalid' : '');
});

const llmRegion = () => within(screen.getByRole('region', { name: 'LLM' }));

const openLLM = async (settings = makeSettings()) => {
  vi.mocked(getSettings).mockResolvedValue(settings);
  vi.mocked(updateSettings).mockResolvedValue(settings);
  const { user } = renderApp('/settings');
  await screen.findByRole('region', { name: 'LLM' });
  return user;
};

const configured = {
  ...makeSettings(),
  llm_base_url: 'https://llm.example/v1',
  llm_model: 'm1',
  llm_api_key: '••••wxyz',
};

test('Enter saves the edited model and retains the saved LLM key', async () => {
  const user = await openLLM(configured);
  const model = llmRegion().getByRole('textbox', { name: 'Default model' });
  await user.clear(model);
  await user.type(model, 'm2{Enter}');

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(updateSettings).toHaveBeenCalledExactlyOnceWith(
    { ...unchangedSettings(configured), llm_model: 'm2', llm_api_key: null },
    expect.any(AbortSignal)
  );
});

test('Enter that confirms an IME composition does not save', async () => {
  await openLLM(configured);
  const model = llmRegion().getByRole('textbox', { name: 'Default model' });
  model.focus();
  model.dispatchEvent(
    new KeyboardEvent('keydown', {
      key: 'Enter',
      isComposing: true,
      bubbles: true,
      cancelable: true,
    })
  );

  expect(updateSettings).not.toHaveBeenCalled();
});

test('saves LLM settings while retaining the API key', async () => {
  const user = await openLLM({ ...makeSettings(), llm_api_key: '••••wxyz' });
  vi.mocked(updateSettings).mockResolvedValue({
    ...configured,
    llm_daily_token_limit: 50000,
  });
  expect(llmRegion().getByLabelText('API key')).toHaveValue('');
  const baseURL = await screen.findByRole('textbox', { name: 'Base URL' });
  expect(llmRegion().getByLabelText('API key')).toHaveAttribute(
    'placeholder',
    'Leave empty to keep the saved API key'
  );

  await user.type(baseURL, 'https://llm.example/v1');
  await user.type(screen.getByRole('textbox', { name: 'Default model' }), 'm1');
  const limit = dailyLimitInput();
  await user.clear(limit);
  await user.type(limit, '50');
  await user.click(screen.getByRole('button', { name: /^Save settings/ }));

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(vi.mocked(updateSettings).mock.lastCall?.[0]).toStrictEqual({
    ...unchangedSettings(configured),
    llm_daily_token_limit: 50000,
  });
  expect(
    screen.getByRole('spinbutton', { name: 'Daily token limit' })
  ).toHaveValue(50);
});

test('requires a model when the base URL is set', async () => {
  const user = await openLLM({ ...configured, llm_model: '' });
  await user.click(screen.getByRole('button', { name: /^Save settings/ }));

  const model = screen.getByLabelText<HTMLInputElement>('Default model');
  expect(model.validationMessage).toBe('Required when the base URL is set.');
  expect(updateSettings).not.toHaveBeenCalled();
});

test('blocks deletion of a saved key while the base URL is set', async () => {
  const user = await openLLM(configured);
  await user.click(llmRegion().getByRole('button', { name: 'Delete API key' }));

  const key = llmRegion().getByLabelText<HTMLInputElement>('API key');
  expect(key.validationMessage).toBe('Required when the base URL is set.');
  expect(updateSettings).not.toHaveBeenCalled();
});

test('blocks deletion of a saved key even with a replacement typed', async () => {
  const user = await openLLM(configured);
  const key = llmRegion().getByLabelText<HTMLInputElement>('API key');
  await user.type(key, 'replacement-key');
  await user.click(llmRegion().getByRole('button', { name: 'Delete API key' }));

  expect(key.validationMessage).toBe('Required when the base URL is set.');
  expect(updateSettings).not.toHaveBeenCalled();
});

test('allows empty model and key after removing the base URL', async () => {
  const user = await openLLM();
  const url = screen.getByLabelText('Base URL');
  const save = screen.getByRole('button', { name: /^Save settings/ });
  await user.type(url, configured.llm_base_url);
  await user.click(save);
  const key = llmRegion().getByLabelText<HTMLInputElement>('API key');
  expect(key.validationMessage).toBe('Required when the base URL is set.');
  expect(updateSettings).not.toHaveBeenCalled();

  await user.clear(url);
  await user.click(save);
  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(updateSettings).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({
      llm_base_url: '',
      llm_model: '',
      llm_api_key: null,
    }),
    expect.any(AbortSignal)
  );
});
