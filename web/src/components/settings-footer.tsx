import { Show } from 'solid-js';
import type { Settings } from '../api/types';
import { useI18n } from '../i18n';
import { ErrorAlert } from './feedback';
import { SaveButtonContent } from './save-button-content';
import { clearField, type SecretName } from './secret-field';

/** The secret each section can delete from its footer. */
export const tabSecrets: Partial<Record<string, SecretName>> = {
  fetch: 'browserless_token',
  llm: 'llm_api_key',
  decision: 'decision_api_key',
  outputAuth: 'rss_auth_password',
};

export const SaveFooter = (props: {
  error: unknown;
  pending: boolean;
  secret?: SecretName;
  settings: Settings;
}) => (
  <>
    <Show when={props.error}>{(error) => <ErrorAlert error={error()} />}</Show>
    <div class="flex flex-wrap items-center gap-3">
      <Show
        when={
          props.secret && props.settings[props.secret] ? props.secret : null
        }
      >
        {(secret) => <DeleteSecret name={secret()} />}
      </Show>
      <SaveButton pending={props.pending} />
    </div>
  </>
);

const DeleteSecret = (props: { name: SecretName }) => {
  const { t } = useI18n();

  return (
    <button
      class="btn btn-error btn-soft"
      type="submit"
      name={clearField(props.name)}
      value="1"
    >
      {t(`settings.${props.name}Clear`)}
    </button>
  );
};

const SaveButton = (props: { pending: boolean }) => {
  const { t } = useI18n();

  return (
    <div class="ms-auto">
      <button class="btn btn-primary" type="submit">
        <SaveButtonContent
          idleLabel={t('settings.save')}
          pendingLabel={t('settings.saving')}
          pending={props.pending}
        />
      </button>
    </div>
  );
};
