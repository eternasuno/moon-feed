import type { JSX } from '@solidjs/web';
import { For, type ParentProps, Show } from 'solid-js';
import { type MessageKey, useI18n } from '../i18n';

type NavProps<Tab extends string> = {
  tabs: ReadonlyArray<Tab>;
  label: string;
  labelOf: (tab: Tab) => MessageKey;
  selected: () => Tab;
  select: (tab: Tab) => void;
  tabId: (tab: Tab) => string;
  panelId: (tab: Tab) => string;
};

const keyTargets = <Tab,>(tabs: ReadonlyArray<Tab>, index: number) => {
  const previous = tabs[(index + tabs.length - 1) % tabs.length];
  const next = tabs[(index + 1) % tabs.length];

  return {
    ArrowUp: previous,
    ArrowLeft: previous,
    ArrowDown: next,
    ArrowRight: next,
    Home: tabs[0],
    End: tabs.at(-1),
  } as Record<string, Tab | undefined>;
};

/**
 * Section navigation: a vertical list beside the panels on wide screens and a
 * scrollable row above them on narrow ones. It is an ARIA tablist.
 */
export const SettingsNav = <Tab extends string>(props: NavProps<Tab>) => {
  const { t } = useI18n();
  const moveFocus = (event: KeyboardEvent, tab: Tab) => {
    const next = keyTargets(props.tabs, props.tabs.indexOf(tab))[event.key];
    if (!next) return;

    event.preventDefault();
    props.select(next);
    document.getElementById(props.tabId(next))?.focus();
  };

  return (
    <div
      class="flex gap-1 overflow-x-auto lg:sticky lg:top-8 lg:flex-col lg:overflow-visible"
      role="tablist"
      aria-label={props.label}
    >
      <For each={props.tabs}>
        {(tab) => (
          <button
            class={[
              'btn btn-ghost shrink-0 justify-start font-normal',
              {
                'bg-primary/10 font-medium text-primary hover:bg-primary/15':
                  props.selected() === tab,
              },
            ]}
            type="button"
            role="tab"
            id={props.tabId(tab)}
            aria-controls={props.panelId(tab)}
            aria-selected={props.selected() === tab ? 'true' : 'false'}
            tabindex={props.selected() === tab ? 0 : -1}
            onClick={() => props.select(tab)}
            onKeyDown={(event) => moveFocus(event, tab)}
          >
            {t(props.labelOf(tab))}
          </button>
        )}
      </For>
    </div>
  );
};

const SaveState = (props: { dirty: boolean }) => {
  const { t } = useI18n();

  return (
    <span
      class={[
        'badge badge-soft gap-1.5',
        props.dirty ? 'badge-warning' : 'badge-success',
      ]}
    >
      <span class="size-1.5 rounded-full bg-current" aria-hidden="true" />
      {t(props.dirty ? 'settings.unsaved' : 'settings.upToDate')}
    </span>
  );
};

type SectionProps = ParentProps<{
  id: string;
  labelledBy: string;
  title: string;
  hint: string;
  active: boolean;
  dirty: boolean;
  /** Rendered at the bottom of the card while the section is shown. */
  footer: () => JSX.Element;
}>;

/**
 * One settings section: a small heading with the save state, then a card
 * whose rows are separated by rules, ending in the save actions.
 */
export const SettingsSection = (props: SectionProps) => (
  <section
    class="@container grid min-w-0 gap-3 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary"
    role="tabpanel"
    id={props.id}
    aria-labelledby={props.labelledBy}
    tabindex={0}
    hidden={!props.active}
  >
    <header class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-xs font-semibold tracking-wider text-base-content/60 uppercase">
        {props.title}
      </h2>
      <SaveState dirty={props.dirty} />
    </header>
    <div class="min-w-0 divide-y divide-base-300 rounded-box border border-base-300 bg-base-100">
      <p class="px-5 py-4 text-sm text-base-content/70 sm:px-6">{props.hint}</p>
      {props.children}
      <Show when={props.active}>
        <footer class="grid gap-3 px-5 py-4 sm:px-6">{props.footer()}</footer>
      </Show>
    </div>
  </section>
);

/** A row of a settings card. */
export const SettingsRow = (props: ParentProps) => (
  <div class="grid min-w-0 gap-5 px-5 py-5 sm:px-6">{props.children}</div>
);
