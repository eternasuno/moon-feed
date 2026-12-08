import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';
import { SecretField } from './secret-field';
import type { SectionProps } from './setting-number';
import { SettingsRow } from './settings-section';

/** The Browserless service, a group of the Fetching tab. */
export const BrowserlessSection = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <SettingsRow>
      <div class="grid min-w-0 gap-5">
        <div class="grid gap-1">
          <h2 class="font-semibold">{t('settings.browserless')}</h2>
          <p class="text-sm text-base-content/70">
            {t('settings.browserlessHint')}
          </p>
        </div>
        <TextField
          name="browserless_endpoint"
          type="url"
          label={t('settings.browserless_endpoint')}
          hint={t('settings.endpointHint')}
          value={props.settings.browserless_endpoint}
          error={fieldError(props.error, 'browserless_endpoint')}
        />
        <SecretField
          name="browserless_token"
          label={t('settings.browserless_token')}
          mask={props.settings.browserless_token}
          error={props.error}
        />
      </div>
    </SettingsRow>
  );
};
