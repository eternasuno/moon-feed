import { useI18n } from '../i18n';
import { SecretField } from './secret-field';
import type { SectionProps } from './setting-number';
import { SettingText } from './setting-text';
import { SettingsRow } from './settings-section';

export const DecisionSection = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <>
      <SettingsRow>
        <SettingText
          {...props}
          name="decision_url"
          type="url"
          placeholder="https://api.typesafe.ai/v1/systemone"
          hint={t('settings.endpointHint')}
        />
      </SettingsRow>
      <SettingsRow>
        <SecretField
          name="decision_api_key"
          label={t('settings.decision_api_key')}
          mask={props.settings.decision_api_key}
          onInput={(event) => event.currentTarget.setCustomValidity('')}
          error={props.error}
        />
      </SettingsRow>
      <SettingsRow>
        <SettingText
          {...props}
          name="decision_model"
          placeholder="jev-latest"
          onInput={(event) => event.currentTarget.setCustomValidity('')}
        />
      </SettingsRow>
    </>
  );
};
