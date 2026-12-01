import type { JSX } from '@solidjs/web';
import { createSignal, createUniqueId, For, Show } from 'solid-js';
import { useI18n } from '../../i18n';

const tabs = ['settings', 'items', 'script'] as const;
type Tab = (typeof tabs)[number];
type Panels = Record<Tab, JSX.Element>;

const nextTab = (tab: Tab, key: string) => {
  const index = tabs.indexOf(tab);
  switch (key) {
    case 'ArrowLeft':
      return tabs[(index + tabs.length - 1) % tabs.length];
    case 'ArrowRight':
      return tabs[(index + 1) % tabs.length];
    case 'Home':
      return tabs[0];
    case 'End':
      return tabs[tabs.length - 1];
    default:
      return undefined;
  }
};

export const FeedTabs = (props: Panels) => {
  const [selected, setSelected] = createSignal<Tab>('settings');
  const [visited, setVisited] = createSignal<ReadonlyArray<Tab>>(['settings']);
  const id = createUniqueId();
  const select = (tab: Tab) => {
    setSelected(tab);
    setVisited((previous) =>
      previous.includes(tab) ? previous : [...previous, tab]
    );
  };

  return (
    <div class="grid gap-5">
      <TabBar id={id} selected={selected()} onSelect={select} />
      <For each={tabs}>
        {(tab) => (
          <div
            role="tabpanel"
            id={`${id}-panel-${tab}`}
            aria-labelledby={`${id}-tab-${tab}`}
            hidden={selected() !== tab}
            tabindex={0}
          >
            <Show when={visited().includes(tab)}>{props[tab]}</Show>
          </div>
        )}
      </For>
    </div>
  );
};

const TabBar = (props: {
  id: string;
  selected: Tab;
  onSelect: (tab: Tab) => void;
}) => {
  const { t } = useI18n();
  const buttons = new Map<Tab, HTMLButtonElement>();
  const move = (event: KeyboardEvent) => {
    const next = nextTab(props.selected, event.key);
    if (!next) return;

    event.preventDefault();
    buttons.get(next)?.focus();
    props.onSelect(next);
  };

  return (
    <div
      role="tablist"
      aria-label={t('feeds.tabs')}
      class="tabs tabs-border"
      onKeyDown={move}
    >
      <For each={tabs}>
        {(tab) => (
          <button
            type="button"
            role="tab"
            id={`${props.id}-tab-${tab}`}
            ref={(button) => {
              buttons.set(tab, button);
            }}
            class={['tab', { 'tab-active': props.selected === tab }]}
            aria-selected={props.selected === tab ? 'true' : 'false'}
            aria-controls={`${props.id}-panel-${tab}`}
            tabindex={props.selected === tab ? 0 : -1}
            onClick={() => props.onSelect(tab)}
          >
            {t(`feeds.${tab}`)}
          </button>
        )}
      </For>
    </div>
  );
};
