import type { JSX } from '@solidjs/web';
import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';

export type SecretName =
  | 'browserless_token'
  | 'llm_api_key'
  | 'decision_api_key'
  | 'rss_auth_password';

/** The form field a delete button submits to clear a saved secret. */
export const clearField = (name: SecretName) => `${name}_clear`;

export const readSecret = (data: FormData, name: SecretName): string | null => {
  if (data.has(clearField(name))) return '';

  const secret = String(data.get(name) ?? '');

  return secret === '' ? null : secret;
};

/**
 * A write-only secret. When one is saved the empty input says that leaving it
 * empty keeps it; typing replaces it. The section footer offers deletion.
 */
export const SecretField = (props: {
  name: SecretName;
  label: string;
  mask: string;
  hint?: string;
  onInput?: JSX.InputHTMLAttributes<HTMLInputElement>['onInput'];
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <TextField
      name={props.name}
      onInput={props.onInput}
      type="password"
      autocomplete="new-password"
      label={props.label}
      hint={props.hint}
      placeholder={props.mask ? t(`settings.${props.name}Keep`) : undefined}
      value=""
      error={fieldError(props.error, props.name)}
    />
  );
};
