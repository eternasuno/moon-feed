import { createSignal, Show } from 'solid-js';
import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';

export const readSecret = (data: FormData, name: string): string | null => {
  if (data.has(`${name}_clear`)) return '';

  const secret = String(data.get(name) ?? '');

  return secret === '' ? null : secret;
};

type SecretFieldProps = {
  name: string;
  label: string;
  /** The accessible name of the control that removes the saved secret. */
  removeLabel: string;
  mask: string;
  error: unknown;
};

/**
 * A write-only secret. Leaving it empty keeps the saved value; typing replaces
 * it; Remove marks it for deletion on the next save, which Undo reverts.
 */
export const SecretField = (props: SecretFieldProps) => {
  const { t } = useI18n();
  const [removing, setRemoving] = createSignal(false, {
    name: 'secret removal pending',
  });

  return (
    <Show
      when={!removing()}
      fallback={<PendingRemoval {...props} onUndo={() => setRemoving(false)} />}
    >
      <TextField
        name={props.name}
        type="password"
        autocomplete="new-password"
        label={props.label}
        hint={
          props.mask
            ? t('settings.secretKeep', { mask: props.mask })
            : t('settings.secretEmpty')
        }
        value=""
        error={fieldError(props.error, props.name)}
        action={
          <Show when={props.mask}>
            <button
              type="button"
              class="link link-hover text-sm text-error"
              aria-label={props.removeLabel}
              onClick={() => setRemoving(true)}
            >
              {t('settings.secretRemove')}
            </button>
          </Show>
        }
      />
    </Show>
  );
};

const PendingRemoval = (props: SecretFieldProps & { onUndo: () => void }) => {
  const { t } = useI18n();

  return (
    <div class="grid min-w-0 gap-2">
      <span class="text-sm font-medium">{props.label}</span>
      <div
        role="status"
        class="flex flex-wrap items-center justify-between gap-2 rounded-field border border-dashed border-error/50 bg-error/5 px-3 py-2 text-sm"
      >
        <input type="hidden" name={`${props.name}_clear`} value="1" />
        <span>{t('settings.secretRemoving', { mask: props.mask })}</span>
        <button
          type="button"
          class="btn btn-ghost btn-xs"
          onClick={() => props.onUndo()}
        >
          {t('settings.secretUndo')}
        </button>
      </div>
    </div>
  );
};
