import { Show } from 'solid-js';
import type { Settings } from '../api/types';
import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';
import { Section } from './page-header';

/** Reads the token field: blank keeps the stored token, the checkbox clears it. */
export const readBrowserlessToken = (data: FormData) => {
  if (data.get('browserless_token_clear')) return '';

  const token = String(data.get('browserless_token') ?? '');

  return token === '' ? null : token;
};

export const BrowserlessSection = (props: {
  settings: Settings;
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <Section
      title={t('settings.browserless')}
      description={t('settings.browserlessHint')}
    >
      <TextField
        name="browserless_endpoint"
        type="url"
        label={t('settings.browserless_endpoint')}
        hint={t('settings.browserless_endpointHint')}
        value={props.settings.browserless_endpoint}
        placeholder="https://chrome.example.com"
        error={fieldError(props.error, 'browserless_endpoint')}
      />
      <TextField
        name="browserless_token"
        type="password"
        autocomplete="new-password"
        label={t('settings.browserless_token')}
        hint={
          props.settings.browserless_token
            ? t('settings.browserless_tokenKeep', {
                mask: props.settings.browserless_token,
              })
            : t('settings.browserless_tokenEmpty')
        }
        value=""
        error={fieldError(props.error, 'browserless_token')}
      />
      <Show when={props.settings.browserless_token}>
        <label class="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            class="checkbox checkbox-sm"
            name="browserless_token_clear"
            value="1"
          />
          {t('settings.browserless_tokenClear')}
        </label>
      </Show>
    </Section>
  );
};
