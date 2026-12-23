import { createUniqueId, For, Show } from 'solid-js';
import { type Locale, useI18n } from '../i18n';
import { themes, useTheme } from '../theme';
import { Icon, type IconName } from './icons';

type PreferenceOption<Value> = {
  value: Value;
  label: string;
  lang?: Locale;
  short?: string;
  icon?: IconName;
};

type PreferenceProps<Value> = {
  label: string;
  icon: IconName;
  value: Value;
  options: ReadonlyArray<PreferenceOption<Value>>;
  select: (value: Value) => void;
};

const themeIcons = { system: 'monitor', light: 'sun', dark: 'moon' } as const;

const languages: ReadonlyArray<PreferenceOption<Locale>> = [
  { value: 'zh', label: '简体中文', short: '中文', lang: 'zh' },
  { value: 'en', label: 'English', short: 'EN', lang: 'en' },
];

const PreferenceRadio = <Value,>(props: {
  name: string;
  option: PreferenceOption<Value>;
  selected: boolean;
  select: (value: Value) => void;
}) => (
  <label
    class={[
      'join-item btn btn-sm has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-primary',
      props.option.icon ? 'w-7 px-0 tooltip tooltip-bottom' : 'px-2',
      props.selected
        ? 'btn-primary btn-soft'
        : 'btn-ghost text-base-content/70',
    ]}
    data-tip={props.option.icon ? props.option.label : undefined}
  >
    <input
      type="radio"
      class="sr-only"
      name={props.name}
      checked={props.selected}
      aria-label={props.option.label}
      lang={props.option.lang}
      onChange={() => props.select(props.option.value)}
    />
    <Show
      when={props.option.icon}
      fallback={<span lang={props.option.lang}>{props.option.short}</span>}
    >
      {(icon) => <Icon name={icon()} class="size-4" />}
    </Show>
  </label>
);

const PreferenceChoice = <Value,>(props: PreferenceProps<Value>) => {
  const id = createUniqueId();

  return (
    <div
      role="radiogroup"
      aria-labelledby={`${id}-label`}
      class="flex min-h-10 min-w-0 items-center gap-1.5"
    >
      <Icon name={props.icon} class="size-5 shrink-0" />
      <span id={`${id}-label`} class="truncate text-sm font-semibold">
        {props.label}
      </span>
      <div class="join ml-auto shrink-0">
        <For each={props.options}>
          {(option) => (
            <PreferenceRadio
              name={id}
              option={option}
              selected={props.value === option.value}
              select={props.select}
            />
          )}
        </For>
      </div>
    </div>
  );
};

export const Preferences = () => {
  const { locale, setLocale, t } = useI18n();
  const { theme, setTheme } = useTheme();

  return (
    <>
      <PreferenceChoice
        label={t('prefs.language')}
        icon="globe"
        value={locale()}
        options={languages}
        select={setLocale}
      />
      <PreferenceChoice
        label={t('prefs.theme')}
        icon="sun"
        value={theme()}
        options={themes.map((value) => ({
          value,
          label: t(`prefs.theme.${value}`),
          icon: themeIcons[value],
        }))}
        select={setTheme}
      />
    </>
  );
};
