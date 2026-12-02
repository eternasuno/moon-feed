import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';
import { Section } from './page-header';
import { SecretField } from './secret-field';
import { type SectionProps, SettingNumber } from './setting-number';

export const LLMSection = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <Section title={t('settings.llm')} description={t('settings.llmHint')}>
      <TextField
        name="llm_base_url"
        type="url"
        label={t('settings.llm_base_url')}
        hint={t('settings.endpointHint')}
        value={props.settings.llm_base_url}
        placeholder="https://api.openai.com/v1"
        error={fieldError(props.error, 'llm_base_url')}
      />
      <SecretField
        name="llm_api_key"
        label={t('settings.llm_api_key')}
        clearLabel={t('settings.llm_api_keyClear')}
        mask={props.settings.llm_api_key}
        error={props.error}
      />
      <TextField
        name="llm_model"
        label={t('settings.llm_model')}
        value={props.settings.llm_model}
        error={fieldError(props.error, 'llm_model')}
      />
      <LLMLimits {...props} />
    </Section>
  );
};

const LLMLimits = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <div class="grid gap-4 sm:grid-cols-2">
      <SettingNumber
        {...props}
        name="llm_timeout_sec"
        unit="seconds"
        min={5}
        max={600}
      />
      <SettingNumber
        {...props}
        name="llm_daily_token_limit"
        unit="tokens"
        min={0}
        hint={t('settings.llm_daily_token_limitHint')}
      />
      <SettingNumber
        {...props}
        name="llm_default_max_tokens"
        unit="tokens"
        min={1}
        max={65536}
      />
      <SettingNumber
        {...props}
        name="llm_max_tokens_cap"
        unit="tokens"
        min={1}
        max={65536}
      />
    </div>
  );
};
