import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';
import { SecretField } from './secret-field';
import type { SectionProps } from './setting-number';

export const BrowserlessSection = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <div class="grid gap-5 border-t border-base-300 pt-5">
      <header class="grid gap-1">
        <h2 class="font-semibold">{t('settings.browserless')}</h2>
        <p class="text-sm text-base-content/70">
          {t('settings.browserlessHint')}
        </p>
      </header>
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
        removeLabel={t('settings.browserless_tokenClear')}
        mask={props.settings.browserless_token}
        error={props.error}
      />
    </div>
  );
};
