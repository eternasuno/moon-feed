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

const focusOption = (event: KeyboardEvent, menu: HTMLElement) => {
  const options = Array.from(menu.querySelectorAll('button'));
  const active = document.activeElement;
  const index =
    active instanceof HTMLButtonElement ? options.indexOf(active) : -1;
  const last = options.length - 1;
  const destinations = {
    ArrowDown: index === last ? 0 : index + 1,
    ArrowUp: index > 0 ? index - 1 : last,
    Home: 0,
    End: last,
  };
  const destination = Object.entries(destinations).find(
    ([key]) => key === event.key
  );
  if (!destination) return;

  event.preventDefault();
  options[destination[1]]?.focus();
};

const PreferenceMenu = <Value,>(props: PreferenceProps<Value>) => {
  const id = createUniqueId();
  let trigger: HTMLButtonElement | undefined;
  let menu: HTMLDivElement | undefined;
  const close = () => {
    menu?.hidePopover();
    trigger?.focus();
  };

  return (
    <div class="min-w-0 tooltip tooltip-right" data-tip={props.label}>
      <PreferenceTrigger
        {...props}
        id={id}
        buttonRef={(element) => {
          trigger = element;
        }}
        open={(event) => menu?.showPopover({ source: event.currentTarget })}
      />
      <PreferenceOptions
        {...props}
        id={id}
        menuRef={(element) => {
          menu = element;
        }}
        close={close}
      />
    </div>
  );
};

const PreferenceTrigger = <Value,>(
  props: PreferenceProps<Value> & {
    id: string;
    buttonRef: (element: HTMLButtonElement) => void;
    open: (event: KeyboardEvent & { currentTarget: HTMLButtonElement }) => void;
  }
) => {
  const selected = () =>
    props.options.find((option) => option.value === props.value);

  return (
    <button
      ref={props.buttonRef}
      type="button"
      class="btn btn-ghost btn-square"
      id={`${props.id}-trigger`}
      aria-label={props.label}
      aria-describedby={`${props.id}-value`}
      aria-haspopup="menu"
      popovertarget={props.id}
      onKeyDown={(event) => {
        if (event.key !== 'ArrowDown') return;

        event.preventDefault();
        props.open(event);
      }}
    >
      <Icon name={props.icon} class="size-5 shrink-0" />
      <span class="sr-only">{props.label}</span>
      <span id={`${props.id}-value`} lang={selected()?.lang} class="sr-only">
        {selected()?.label}
      </span>
    </button>
  );
};

const PreferenceOptions = <Value,>(
  props: PreferenceProps<Value> & {
    id: string;
    menuRef: (element: HTMLDivElement) => void;
    close: () => void;
  }
) => (
  <div
    ref={props.menuRef}
    id={props.id}
    class="dropdown dropdown-right dropdown-end menu w-40 rounded-box border border-base-300 bg-base-100 p-1 shadow-lg"
    aria-labelledby={`${props.id}-trigger`}
    role="menu"
    popover="auto"
    onToggle={(event) => {
      if (event.newState !== 'open') return;

      event.currentTarget
        .querySelector<HTMLButtonElement>('[aria-checked=true]')
        ?.focus();
    }}
    onKeyDown={(event) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        props.close();

        return;
      }

      focusOption(event, event.currentTarget);
    }}
    onFocusOut={(event) => {
      const next = event.relatedTarget;
      if (next instanceof Node && event.currentTarget.contains(next)) return;

      event.currentTarget.hidePopover();
    }}
  >
    <ul role="none">
      <For each={props.options}>
        {(option) => (
          <PreferenceItem
            option={option}
            selected={props.value === option.value}
            select={() => {
              props.close();
              props.select(option.value);
            }}
          />
        )}
      </For>
    </ul>
  </div>
);

const PreferenceItem = <Value,>(props: {
  option: PreferenceOption<Value>;
  selected: boolean;
  select: () => void;
}) => (
  <li role="none">
    <button
      type="button"
      role="menuitemradio"
      tabindex="-1"
      lang={props.option.lang}
      aria-checked={props.selected ? 'true' : 'false'}
      class="justify-between"
      onClick={() => props.select()}
    >
      {props.option.label}
      <Show when={props.selected}>
        <Icon name="check" />
      </Show>
    </button>
  </li>
);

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
        ? 'btn-soft btn-primary'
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
      class="flex min-h-10 min-w-0 items-center gap-1.5 px-4"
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

const Preference = <Value,>(
  props: PreferenceProps<Value> & { compact?: boolean }
) => (
  <Show when={props.compact} fallback={<PreferenceChoice {...props} />}>
    <PreferenceMenu {...props} />
  </Show>
);

export const Preferences = (props: { compact?: boolean }) => {
  const { locale, setLocale, t } = useI18n();
  const { theme, setTheme } = useTheme();

  return (
    <>
      <Preference
        label={t('prefs.language')}
        icon="globe"
        value={locale()}
        options={languages}
        select={setLocale}
        compact={props.compact}
      />
      <Preference
        label={t('prefs.theme')}
        icon="sun"
        value={theme()}
        options={themes.map((value) => ({
          value,
          label: t(`prefs.theme.${value}`),
          icon: themeIcons[value],
        }))}
        select={setTheme}
        compact={props.compact}
      />
    </>
  );
};
