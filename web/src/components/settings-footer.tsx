import { Show } from 'solid-js';
import type { Settings } from '../api/types';
import { useI18n } from '../i18n';
import { ErrorAlert } from './feedback';
import { clearField, type SecretName } from './secret-field';

/** The secret each section can delete from its footer. */
export const tabSecrets: Partial<Record<string, SecretName>> = {
  fetch: 'browserless_token',
  llm: 'llm_api_key',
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
        {(secret) => <DeleteSecret name={secret()} pending={props.pending} />}
      </Show>
      <SaveButton pending={props.pending} />
    </div>
  </>
);

const DeleteSecret = (props: { name: SecretName; pending: boolean }) => {
  const { t } = useI18n();

  return (
    <button
      class="btn btn-error btn-soft"
      type="submit"
      name={clearField(props.name)}
      value="1"
      disabled={props.pending}
    >
      {t(`settings.${props.name}Clear`)}
    </button>
  );
};

const SaveButton = (props: { pending: boolean }) => {
  const { t } = useI18n();

  return (
    <div class="ms-auto">
      <button class="btn btn-primary" type="submit" disabled={props.pending}>
        <span class="grid">
          <span
            class={['col-start-1 row-start-1', { invisible: props.pending }]}
            aria-hidden={props.pending ? 'true' : undefined}
          >
            {t('settings.save')}
          </span>
          <span
            class={[
              'col-start-1 row-start-1 flex items-center gap-2',
              { invisible: !props.pending },
            ]}
            aria-hidden={props.pending ? undefined : 'true'}
          >
            <span
              class="loading loading-spinner loading-xs"
              aria-hidden="true"
            />
            {t('settings.saving')}
          </span>
        </span>
      </button>
    </div>
  );
};
