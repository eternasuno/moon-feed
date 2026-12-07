import { createUniqueId, For, Show } from 'solid-js';
import { type Locale, useI18n } from '../i18n';
import { themes, useTheme } from '../theme';
import { Icon, type IconName } from './icons';

type Placement = 'above' | 'below' | 'beside';

type PreferenceOption<Value> = { value: Value; label: string; lang?: Locale };

type PreferenceMenuProps<Value> = {
  label: string;
  icon: IconName;
  value: Value;
  options: ReadonlyArray<PreferenceOption<Value>>;
  select: (value: Value) => void;
  placement: Placement;
  compact?: boolean;
};

const directions = {
  above: 'dropdown-top dropdown-start',
  below: 'dropdown-bottom dropdown-end',
  beside: 'dropdown-right dropdown-end',
} satisfies Record<Placement, string>;

const languages: ReadonlyArray<PreferenceOption<Locale>> = [
  { value: 'zh', label: '简体中文', lang: 'zh' },
  { value: 'en', label: 'English', lang: 'en' },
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

const PreferenceMenu = <Value,>(props: PreferenceMenuProps<Value>) => {
  const id = createUniqueId();
  let trigger: HTMLButtonElement | undefined;
  let menu: HTMLDivElement | undefined;
  const close = () => {
    menu?.hidePopover();
    trigger?.focus();
  };

  return (
    <div
      class={['min-w-0', { 'tooltip tooltip-right': props.compact }]}
      data-tip={props.compact ? props.label : undefined}
    >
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
  props: PreferenceMenuProps<Value> & {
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
      class={[
        'btn btn-ghost',
        props.compact ? 'btn-square' : 'w-full justify-start',
      ]}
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
      <span class={props.compact ? 'sr-only' : 'truncate'}>{props.label}</span>
      <span
        id={`${props.id}-value`}
        lang={selected()?.lang}
        class={
          props.compact ? 'sr-only' : 'ml-auto truncate text-base-content/70'
        }
      >
        {selected()?.label}
      </span>
      <Show when={!props.compact}>
        <Icon name="chevron" class="size-3 shrink-0" />
      </Show>
    </button>
  );
};

const PreferenceOptions = <Value,>(
  props: PreferenceMenuProps<Value> & {
    id: string;
    menuRef: (element: HTMLDivElement) => void;
    close: () => void;
  }
) => (
  <div
    ref={props.menuRef}
    id={props.id}
    class={[
      'dropdown menu w-40 rounded-box border border-base-300 bg-base-100 p-1 shadow-lg',
      directions[props.placement],
    ]}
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

export const Preferences = (props: {
  placement: Placement;
  compact?: boolean;
}) => {
  const { locale, setLocale, t } = useI18n();
  const { theme, setTheme } = useTheme();

  return (
    <>
      <PreferenceMenu
        label={t('prefs.language')}
        icon="globe"
        value={locale()}
        options={languages}
        select={setLocale}
        placement={props.placement}
        compact={props.compact}
      />
      <PreferenceMenu
        label={t('prefs.theme')}
        icon="sun"
        value={theme()}
        options={themes.map((value) => ({
          value,
          label: t(`prefs.theme.${value}`),
        }))}
        select={setTheme}
        placement={props.placement}
        compact={props.compact}
      />
    </>
  );
};
