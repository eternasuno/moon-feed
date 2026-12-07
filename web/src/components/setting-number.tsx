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
    unit: 'minutes' | 'seconds' | 'items' | 'mib' | 'workers' | 'tokens';
    min: number;
    max?: number;
    hint?: string;
  }
) => {
  const { t, locale } = useI18n();
  const range = () => {
    const min = props.min.toLocaleString(locale());
    const max = props.max?.toLocaleString(locale());

    return max === undefined ? `≥ ${min}` : `${min}–${max}`;
  };

  return (
    <NumberField
      name={props.name}
      label={t(`settings.${props.name}`)}
      unit={t(`settings.unit.${props.unit}`)}
      range={range()}
      hint={props.hint}
      value={props.settings[props.name]}
      min={props.min}
      max={props.max}
      error={fieldError(props.error, props.name)}
    />
  );
};
