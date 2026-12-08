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
      class="tabs tabs-border flex-nowrap overflow-x-auto border-b border-base-300"
      aria-label={props.label}
    >
      <For each={props.tabs}>
        {(tab) => (
          <button
            type="button"
            role="tab"
            id={props.tabId(tab)}
            class={[
              'tab shrink-0 px-3 sm:px-5',
              { 'tab-active': props.selected === tab },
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
