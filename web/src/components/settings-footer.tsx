import { Show } from 'solid-js';
import { useI18n } from '../i18n';
import { ErrorAlert } from './feedback';
import { SaveButtonContent } from './save-button-content';
import { clearField, type SecretName } from './secret-field';

const SaveState = (props: { dirty: boolean }) => {
  const { t } = useI18n();

  return (
    <span class="inline-flex items-center gap-2 text-sm text-base-content/70">
      <span
        class={[
          'size-2 rounded-full',
          props.dirty ? 'bg-warning' : 'bg-success',
        ]}
        aria-hidden="true"
      />
      {t(props.dirty ? 'settings.unsaved' : 'settings.upToDate')}
    </span>
  );
};

export const SaveBar = (props: {
  error: unknown;
  pending: boolean;
  dirty: boolean;
  buttonRef: (button: HTMLButtonElement) => void;
}) => {
  const { t } = useI18n();

  return (
    <div class="sticky bottom-4 z-10 grid gap-3 rounded-box border border-base-300 bg-base-100 px-5 py-3 shadow-lg sm:px-6">
      <Show when={props.error}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
      <div class="flex flex-wrap items-center gap-3">
        <SaveState dirty={props.dirty} />
        <div class="ms-auto">
          <button ref={props.buttonRef} class="btn btn-primary" type="submit">
            <SaveButtonContent
              idleLabel={t('settings.save')}
              pendingLabel={t('settings.saving')}
              pending={props.pending}
            />
          </button>
        </div>
      </div>
    </div>
  );
};

export const DeleteSecret = (props: { name: SecretName }) => {
  const { t } = useI18n();

  return (
    <button
      class="btn btn-sm btn-ghost text-error"
      type="submit"
      name={clearField(props.name)}
      value="1"
    >
      {t(`settings.${props.name}Clear`)}
    </button>
  );
};
