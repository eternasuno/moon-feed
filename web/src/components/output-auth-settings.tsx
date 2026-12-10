import { useI18n } from '../i18n';
import { SecretField } from './secret-field';
import type { SectionProps } from './setting-number';
import { SettingText } from './setting-text';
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
        <SettingText
          {...props}
          name="rss_auth_username"
          hint={t('settings.rss_auth_usernameHint')}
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
