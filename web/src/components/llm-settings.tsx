import { useI18n } from '../i18n';
import { fieldError, NumberField } from './form-fields';
import { SecretField } from './secret-field';
import { type SectionProps, SettingNumber } from './setting-number';
import { SettingText } from './setting-text';
import { SettingsRow } from './settings-section';

export const LLMSection = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <>
      <SettingsRow>
        <SettingText
          {...props}
          name="llm_base_url"
          type="url"
          hint={t('settings.endpointHint')}
        />
      </SettingsRow>
      <SettingsRow>
        <SecretField
          name="llm_api_key"
          label={t('settings.llm_api_key')}
          mask={props.settings.llm_api_key}
          onInput={(event) => event.currentTarget.setCustomValidity('')}
          error={props.error}
        />
      </SettingsRow>
      <SettingsRow>
        <SettingText
          {...props}
          name="llm_model"
          onInput={(event) => event.currentTarget.setCustomValidity('')}
        />
      </SettingsRow>
      <SettingsRow>
        <LLMLimits {...props} />
      </SettingsRow>
    </>
  );
};

const LLMLimits = (props: SectionProps) => (
  <div class="grid gap-5 @lg:grid-cols-2">
    <SettingNumber
      {...props}
      name="llm_timeout_sec"
      unit="seconds"
      min={5}
      max={600}
    />
    <DailyTokenLimit {...props} />
  </div>
);

const limitInThousands = (tokens: number | bigint) => {
  const tenths = (BigInt(tokens) + 50n) / 100n;
  const whole = tenths / 10n;
  const fraction = tenths % 10n;

  return fraction ? `${whole}.${fraction}` : String(whole);
};

const DailyTokenLimit = (props: SectionProps) => {
  const { t } = useI18n();
  const name = 'llm_daily_token_limit';

  return (
    <NumberField
      name={name}
      label={t(`settings.${name}`)}
      unit={t('settings.unit.kTokens')}
      hint={`≥ 0 · ${t('settings.llm_daily_token_limitHint')}`}
      value={limitInThousands(props.settings[name])}
      step="0.1"
      min={0}
      onInput={(event) => event.currentTarget.setCustomValidity('')}
      error={fieldError(props.error, name)}
    />
  );
};
