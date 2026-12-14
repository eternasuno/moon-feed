import type { Settings } from '../api/types';
import { useI18n } from '../i18n';
import { fieldError, TextField } from './form-fields';
import type { SecretName } from './secret-field';
import type { SectionProps } from './setting-number';

type TextSetting = {
  [Key in keyof Settings]: Settings[Key] extends string ? Key : never;
}[Exclude<keyof Settings, SecretName>];

export const SettingText = (
  props: SectionProps & {
    name: TextSetting;
    type?: 'url';
    hint?: string;
    placeholder?: string;
    required?: boolean;
    pattern?: string;
  }
) => {
  const { t } = useI18n();

  return (
    <TextField
      name={props.name}
      label={t(`settings.${props.name}`)}
      value={props.settings[props.name]}
      error={fieldError(props.error, props.name)}
      type={props.type}
      hint={props.hint}
      placeholder={props.placeholder}
      required={props.required}
      pattern={props.pattern}
    />
  );
};
