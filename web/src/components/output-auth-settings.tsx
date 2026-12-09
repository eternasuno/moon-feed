import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';
import { SecretField } from './secret-field';
import type { SectionProps } from './setting-number';
import { SettingsRow } from './settings-section';

export const OutputAuthSection = (props: SectionProps) => {
  const { t } = useI18n();
  const passwordHint = () =>
    props.settings.rss_auth_password
      ? t('settings.rss_auth_passwordSet', {
          mask: props.settings.rss_auth_password,
        })
      : t('settings.rss_auth_passwordHint');

  return (
    <>
      <SettingsRow>
        <TextField
          name="rss_auth_username"
          label={t('settings.rss_auth_username')}
          value={props.settings.rss_auth_username}
          hint={t('settings.rss_auth_usernameHint')}
          error={fieldError(props.error, 'rss_auth_username')}
        />
      </SettingsRow>
      <SettingsRow>
        <SecretField
          name="rss_auth_password"
          label={t('settings.rss_auth_password')}
          mask={props.settings.rss_auth_password}
          hint={passwordHint()}
          error={props.error}
        />
      </SettingsRow>
    </>
  );
};
