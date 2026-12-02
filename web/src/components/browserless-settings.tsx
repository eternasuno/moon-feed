import type { Settings } from '../api/types';
import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';
import { Section } from './page-header';
import { SecretField } from './secret-field';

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
        hint={t('settings.endpointHint')}
        value={props.settings.browserless_endpoint}
        placeholder="https://chrome.example.com"
        error={fieldError(props.error, 'browserless_endpoint')}
      />
      <SecretField
        name="browserless_token"
        label={t('settings.browserless_token')}
        clearLabel={t('settings.browserless_tokenClear')}
        mask={props.settings.browserless_token}
        error={props.error}
      />
    </Section>
  );
};
