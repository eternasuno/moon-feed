import { screen, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError, getSettings, updateSettings } from '../src/api/client';
import { makeSettings } from './fixtures';
import { renderApp } from './render';

const openDecision = async () => {
  const { user } = renderApp('/settings');
  await user.click(await screen.findByRole('tab', { name: 'Decision' }));
  const panel = within(screen.getByRole('tabpanel', { name: 'Decision' }));

  return {
    user,
    url: panel.getByRole('textbox', { name: 'Endpoint URL' }),
    key: panel.getByLabelText('API key'),
    model: panel.getByRole('textbox', { name: 'Model' }),
    save: screen.getByRole('button', { name: /^Save settings/ }),
  };
};

const saved = {
  ...makeSettings(),
  decision_url: 'https://decision.example/decide',
  decision_model: 'custom-model',
  decision_api_key: '••••abcd',
};

const unchanged = {
  ...saved,
  browserless_token: null,
  llm_api_key: null,
  rss_auth_password: null,
  decision_api_key: null,
};

test('shows Decision defaults as placeholders and saves trimmed settings', async () => {
  vi.mocked(updateSettings).mockResolvedValue(saved);
  const { user, url, model, key, save } = await openDecision();
  expect(url).toHaveValue('');
  expect(url).toHaveAttribute(
    'placeholder',
    'https://api.typesafe.ai/v1/systemone'
  );
  expect(model).toHaveValue('');
  expect(model).toHaveAttribute('placeholder', 'jev-latest');
  await user.type(url, ` ${saved.decision_url} `);
  await user.type(model, ` ${saved.decision_model} `);
  await user.type(key, 'decision-abcd');
  await user.click(save);

  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(updateSettings).toHaveBeenCalledExactlyOnceWith(
    { ...unchanged, decision_api_key: 'decision-abcd' },
    expect.any(AbortSignal)
  );
});

test.each([false, true])(
  'submits a saved Decision key with delete=%s',
  async (remove) => {
    vi.mocked(getSettings).mockResolvedValue(saved);
    vi.mocked(updateSettings).mockResolvedValue(
      remove ? { ...saved, decision_api_key: '' } : saved
    );
    const { user, url, model, key, save } = await openDecision();
    expect(url).toHaveValue(saved.decision_url);
    expect(model).toHaveValue(saved.decision_model);
    expect(key).toHaveValue('');
    expect(key).toHaveAttribute(
      'placeholder',
      'Leave empty to keep the saved API key'
    );
    if (remove) await user.clear(url);
    await user.click(
      remove ? screen.getByRole('button', { name: 'Delete API key' }) : save
    );

    expect(await screen.findByText('Settings saved.')).toBeVisible();
    expect(updateSettings).toHaveBeenCalledExactlyOnceWith(
      remove
        ? { ...unchanged, decision_url: '', decision_api_key: '' }
        : unchanged,
      expect.any(AbortSignal)
    );
  }
);

test('attaches a decision_url validation error to the Decision endpoint', async () => {
  vi.mocked(updateSettings).mockRejectedValue(
    new ApiError('validation', 'invalid endpoint', 400, 'decision_url')
  );
  const { user, url, model, key, save } = await openDecision();
  await user.type(url, 'https://invalid.example');
  await user.type(model, 'm');
  await user.type(key, 'k');
  await user.click(save);

  const message = 'Check the information you entered. invalid endpoint';
  expect(await screen.findByText(message)).toBeVisible();
  expect(url).toHaveAttribute('aria-invalid', 'true');
  expect(url).toHaveAccessibleDescription(/invalid endpoint/);
  expect(url).toHaveFocus();
});

const required = 'Required when the endpoint URL is set.';

test('requires a model and an API key when the endpoint URL is set', async () => {
  const { user, url, model, key, save } = await openDecision();
  await user.type(url, saved.decision_url);
  await user.click(save);

  expect(model).toHaveProperty('validationMessage', required);
  expect(key).toHaveProperty('validationMessage', required);
  expect(updateSettings).not.toHaveBeenCalled();

  await user.type(model, 'm');
  await user.type(key, 'k');
  await user.click(save);
  expect(await screen.findByText('Settings saved.')).toBeVisible();
});

test('blocks deleting the saved Decision key while the endpoint URL is set', async () => {
  vi.mocked(getSettings).mockResolvedValue(saved);
  const { user, key } = await openDecision();
  const panel = within(screen.getByRole('tabpanel', { name: 'Decision' }));
  await user.click(panel.getByRole('button', { name: 'Delete API key' }));

  expect(key).toHaveProperty('validationMessage', required);
  expect(updateSettings).not.toHaveBeenCalled();
});
