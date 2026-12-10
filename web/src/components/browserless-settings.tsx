import { useI18n } from '../i18n';
import { SecretField } from './secret-field';
import type { SectionProps } from './setting-number';
import { SettingText } from './setting-text';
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
        <SettingText
          {...props}
          name="browserless_endpoint"
          type="url"
          hint={t('settings.endpointHint')}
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
