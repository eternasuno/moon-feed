import { For } from 'solid-js';

type TabListProps<Tab extends string> = {
  tabs: ReadonlyArray<Tab>;
  label: string;
  labelOf: (tab: Tab) => string;
  selected: Tab;
  onSelect: (tab: Tab) => void;
  tabId: (tab: Tab) => string;
  panelId: (tab: Tab) => string;
};

const keyTarget = <Tab,>(tabs: ReadonlyArray<Tab>, tab: Tab, key: string) => {
  const index = tabs.indexOf(tab);
  const targets: Record<string, Tab | undefined> = {
    ArrowLeft: tabs[(index + tabs.length - 1) % tabs.length],
    ArrowRight: tabs[(index + 1) % tabs.length],
    Home: tabs[0],
    End: tabs.at(-1),
  };

  return targets[key];
};

/** A horizontal ARIA tablist with an underlined active tab. */
export const TabList = <Tab extends string>(props: TabListProps<Tab>) => {
  const moveFocus = (event: KeyboardEvent, tab: Tab) => {
    const next = keyTarget(props.tabs, tab, event.key);
    if (!next) return;

    event.preventDefault();
    props.onSelect(next);
    document.getElementById(props.tabId(next))?.focus();
  };

  return (
    <div
      role="tablist"
      class="tabs tabs-border shrink-0 flex-wrap bg-base-100 gap-y-1 border-b border-base-300"
      aria-label={props.label}
    >
      <For each={props.tabs}>
        {(tab) => (
          <button
            type="button"
            role="tab"
            id={props.tabId(tab)}
            class={[
              'tab min-h-11 h-auto max-w-full wrap-anywhere whitespace-normal px-3 focus-visible:outline-2 focus-visible:outline-primary',
              props.selected === tab
                ? 'tab-active text-primary [--tab-border-color:var(--color-primary)]'
                : 'text-base-content/80',
            ]}
            tabindex={props.selected === tab ? 0 : -1}
            aria-selected={props.selected === tab ? 'true' : 'false'}
            aria-controls={props.panelId(tab)}
            onClick={() => props.onSelect(tab)}
            onKeyDown={(event) => moveFocus(event, tab)}
          >
            {props.labelOf(tab)}
          </button>
        )}
      </For>
    </div>
  );
};
