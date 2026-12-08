import { createUniqueId, Show } from 'solid-js';
import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';
import { SecretField } from './secret-field';
import { type SectionProps, SettingNumber } from './setting-number';
import { SettingsRow } from './settings-section';

export const LLMSection = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <>
      <SettingsRow>
        <TextField
          name="llm_base_url"
          type="url"
          label={t('settings.llm_base_url')}
          hint={t('settings.endpointHint')}
          value={props.settings.llm_base_url}
          error={fieldError(props.error, 'llm_base_url')}
        />
      </SettingsRow>
      <SettingsRow>
        <SecretField
          name="llm_api_key"
          label={t('settings.llm_api_key')}
          mask={props.settings.llm_api_key}
          error={props.error}
        />
      </SettingsRow>
      <SettingsRow>
        <TextField
          name="llm_model"
          label={t('settings.llm_model')}
          value={props.settings.llm_model}
          error={fieldError(props.error, 'llm_model')}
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

const DailyTokenLimit = (props: SectionProps) => {
  const { t, translateError } = useI18n();
  const id = createUniqueId();
  const name = 'llm_daily_token_limit';
  const error = () => fieldError(props.error, name);

  return (
    <div class="fieldset min-w-0 gap-2 p-0">
      <label class="text-sm font-medium" for={id}>
        {t(`settings.${name}`)}
      </label>
      <div
        class={[
          'input w-full has-[:user-invalid]:input-error',
          { 'input-error': Boolean(error()) },
        ]}
      >
        <input
          id={id}
          name={name}
          type="number"
          inputmode="numeric"
          min={0}
          required
          defaultValue={String(props.settings[name])}
          onInput={(event) => event.currentTarget.setCustomValidity('')}
          aria-invalid={error() ? 'true' : undefined}
          aria-describedby={`${id}-unit ${id}-hint${error() ? ` ${id}-error` : ''}`}
        />
        <span id={`${id}-unit`} class="text-sm text-base-content/70">
          {t('settings.unit.tokens')}
        </span>
      </div>
      <p id={`${id}-hint`} class="text-sm text-base-content/70">
        ≥ 0 · {t('settings.llm_daily_token_limitHint')}
      </p>
      <Show when={error()}>
        {(failure) => (
          <p
            id={`${id}-error`}
            role="alert"
            class="wrap-anywhere text-sm text-error"
          >
            {translateError(failure())}
          </p>
        )}
      </Show>
    </div>
  );
};
