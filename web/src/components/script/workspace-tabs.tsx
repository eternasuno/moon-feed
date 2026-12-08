import { createUniqueId, For, type ParentProps } from 'solid-js';
import { useI18n } from '../../i18n';

export type WorkspaceTab = 'code' | 'settings' | 'history';

export const useWorkspaceTabs = () => {
  const id = createUniqueId();

  return {
    tabId: (tab: WorkspaceTab) => `${id}-${tab}-tab`,
    panelId: (tab: WorkspaceTab) => `${id}-${tab}-panel`,
  };
};

type TabIds = ReturnType<typeof useWorkspaceTabs>;

type TabProps = TabIds & {
  selected: WorkspaceTab;
  hasHistory: boolean;
  onSelect: (tab: WorkspaceTab) => void;
};

const tabLabels = {
  code: 'script.code',
  settings: 'nav.settings',
  history: 'script.history',
} as const;

export const WorkspaceTabs = (props: TabProps) => {
  const { t } = useI18n();
  const tabs = (): Array<WorkspaceTab> =>
    props.hasHistory ? ['code', 'settings', 'history'] : ['code', 'settings'];
  const moveFocus = (event: KeyboardEvent, tab: WorkspaceTab) => {
    const available = tabs();
    const index = available.indexOf(tab);
    const next = {
      ArrowLeft: available[(index + available.length - 1) % available.length],
      ArrowRight: available[(index + 1) % available.length],
      Home: available[0],
      End: available.at(-1),
    }[event.key];
    if (!next) return;

    event.preventDefault();
    props.onSelect(next);
    document.getElementById(props.tabId(next))?.focus();
  };

  return (
    <div
      role="tablist"
      class="tabs tabs-border border-b border-base-300"
      aria-label={t('scripts.title')}
    >
      <For each={tabs()}>
        {(tab) => <TabButton {...props} tab={tab} onMoveFocus={moveFocus} />}
      </For>
    </div>
  );
};

const TabButton = (
  props: TabProps & {
    tab: WorkspaceTab;
    onMoveFocus: (event: KeyboardEvent, tab: WorkspaceTab) => void;
  }
) => {
  const { t } = useI18n();
  const active = () => props.selected === props.tab;

  return (
    <button
      type="button"
      role="tab"
      id={props.tabId(props.tab)}
      class={['tab px-3 sm:px-5', { 'tab-active': active() }]}
      tabindex={active() ? 0 : -1}
      aria-selected={active() ? 'true' : 'false'}
      aria-controls={props.panelId(props.tab)}
      onClick={() => props.onSelect(props.tab)}
      onKeyDown={(event) => props.onMoveFocus(event, props.tab)}
    >
      {t(tabLabels[props.tab])}
    </button>
  );
};

export const WorkspacePanel = (
  props: ParentProps<
    TabIds & {
      tab: WorkspaceTab;
      active: boolean;
    }
  >
) => (
  <section
    role="tabpanel"
    id={props.panelId(props.tab)}
    aria-labelledby={props.tabId(props.tab)}
    tabindex={0}
    hidden={!props.active}
  >
    {props.children}
  </section>
);
