import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';
import { SecretField } from './secret-field';
import type { SectionProps } from './setting-number';
import { SettingsRow } from './settings-section';

export const BrowserlessSection = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <>
      <SettingsRow>
        <TextField
          name="browserless_endpoint"
          type="url"
          label={t('settings.browserless_endpoint')}
          hint={t('settings.endpointHint')}
          value={props.settings.browserless_endpoint}
          error={fieldError(props.error, 'browserless_endpoint')}
        />
      </SettingsRow>
      <SettingsRow>
        <SecretField
          name="browserless_token"
          label={t('settings.browserless_token')}
          mask={props.settings.browserless_token}
          error={props.error}
        />
      </SettingsRow>
    </>
  );
};
