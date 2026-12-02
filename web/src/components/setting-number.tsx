import type { Settings } from '../api/types';
import { useI18n } from '../i18n';
import { fieldError, NumberField } from './form-fields';

export type SectionProps = { settings: Settings; error: unknown };

type NumericSetting = {
  [Key in keyof Settings]: Settings[Key] extends number ? Key : never;
}[keyof Settings];

export const SettingNumber = (
  props: SectionProps & {
    name: NumericSetting;
    unit:
      | 'minutes'
      | 'seconds'
      | 'items'
      | 'bytes'
      | 'workers'
      | 'entries'
      | 'tokens';
    min: number;
    max?: number;
    hint?: string;
  }
) => {
  const { t } = useI18n();

  return (
    <NumberField
      name={props.name}
      label={t(`settings.${props.name}`)}
      unit={t(`settings.unit.${props.unit}`)}
      hint={props.hint}
      value={props.settings[props.name]}
      min={props.min}
      max={props.max}
      required
      error={fieldError(props.error, props.name)}
    />
  );
};
