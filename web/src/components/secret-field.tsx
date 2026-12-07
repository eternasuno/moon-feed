import { Show } from 'solid-js';
import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';

export const readSecret = (data: FormData, name: string): string | null => {
  if (data.has(`${name}_clear`)) return '';

  const secret = String(data.get(name) ?? '');

  return secret === '' ? null : secret;
};

export const SecretField = (props: {
  name: string;
  label: string;
  clearLabel: string;
  mask: string;
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <div class="grid gap-3">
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
        <label class="label w-fit whitespace-normal text-sm text-base-content">
          <input
            type="checkbox"
            class="checkbox checkbox-sm"
            name={`${props.name}_clear`}
          />
          {props.clearLabel}
        </label>
      </Show>
    </div>
  );
};
