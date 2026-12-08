import { screen } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { getSettings, updateSettings } from '../src/api/client';
import { makeSettings } from './fixtures';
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
    const fetchMock = vi.fn<typeof fetch>(
      async () =>
        new Response(json, { headers: { 'Content-Type': 'application/json' } })
    );
    vi.stubGlobal('fetch', fetchMock);

    try {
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
    } finally {
      vi.unstubAllGlobals();
    }
  }
);

test('rejects a quoted token limit in the response', async () => {
  const json = JSON.stringify({
    ...makeSettings(),
    llm_daily_token_limit: '0017',
  });
  vi.stubGlobal(
    'fetch',
    vi.fn(
      async () =>
        new Response(json, {
          headers: { 'Content-Type': 'application/json' },
        })
    )
  );
  try {
    await expect(settingsClient.getSettings()).rejects.toMatchObject({
      code: 'internal',
    });
  } finally {
    vi.unstubAllGlobals();
  }
});

test('rejects an int64 overflow and preserves the exact maximum on save', async () => {
  const settings = { ...makeSettings(), llm_daily_token_limit: maxInt64 };
  vi.mocked(getSettings).mockResolvedValue(settings);
  vi.mocked(updateSettings).mockResolvedValue({ ...settings });
  const { user } = renderApp('/settings');
  await user.click(await screen.findByRole('tab', { name: 'LLM' }));
  const limit = screen.getByRole<HTMLInputElement>('spinbutton', {
    name: 'Daily token limit',
  });
  const save = screen.getByRole('button', { name: /^Save settings/ });
  expect(limit.value).toBe(String(maxInt64));

  await user.clear(limit);
  await user.type(limit, String(maxInt64 + 1n));
  await user.click(save);
  expect(limit).toBeInvalid();
  expect(updateSettings).not.toHaveBeenCalled();

  await user.clear(limit);
  await user.type(limit, String(maxInt64));
  await user.click(save);
  expect(await screen.findByText('Settings saved.')).toBeVisible();
  expect(updateSettings).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({ llm_daily_token_limit: maxInt64 }),
    expect.any(AbortSignal)
  );
  expect(
    screen.getByRole<HTMLInputElement>('spinbutton', {
      name: 'Daily token limit',
    }).value
  ).toBe(String(maxInt64));
});
