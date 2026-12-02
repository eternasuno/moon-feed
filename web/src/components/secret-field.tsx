import { Show } from 'solid-js';
import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';

/** Reads a secret field: blank keeps the stored value, the checkbox clears it. */
export const readSecret = (data: FormData, name: string) => {
  if (data.get(`${name}_clear`)) return '';

  const value = String(data.get(name) ?? '');

  return value === '' ? null : value;
};

export const SecretField = (props: {
  name: string;
  label: string;
  clearLabel: string;
  /** Masked stored value; empty when none is set. */
  mask: string;
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <>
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
      />
      <Show when={props.mask}>
        <label class="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            class="checkbox checkbox-sm"
            name={`${props.name}_clear`}
            value="1"
          />
          {props.clearLabel}
        </label>
      </Show>
    </>
  );
};
