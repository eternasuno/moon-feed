import { createUniqueId, type ParentProps } from 'solid-js';
import { useI18n } from '../../i18n';
import { TabList } from '../tab-list';

export type WorkspaceTab = 'preview' | 'settings' | 'history' | 'cache';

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
  onSelect: (tab: WorkspaceTab) => void;
};

const tabLabels = {
  preview: 'script.preview',
  settings: 'nav.settings',
  history: 'script.history',
  cache: 'script.cacheTab',
} as const;

export const WorkspaceTabs = (props: TabProps) => {
  const { t } = useI18n();

  return (
    <TabList
      tabs={['preview', 'settings', 'history', 'cache']}
      label={t('scripts.title')}
      labelOf={(tab) => t(tabLabels[tab])}
      selected={props.selected}
      onSelect={props.onSelect}
      tabId={props.tabId}
      panelId={props.panelId}
    />
  );
};

export const WorkspacePanel = (
  props: ParentProps<
    TabIds & {
      tab: WorkspaceTab;
      selected: WorkspaceTab;
    }
  >
) => (
  <section
    role="tabpanel"
    data-settings-panel={props.tab === 'settings' ? '' : undefined}
    class="min-w-0 flex-1 p-4 sm:p-5 workbench:min-h-0 workbench:overflow-y-auto focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary"
    id={props.panelId(props.tab)}
    aria-labelledby={props.tabId(props.tab)}
    // biome-ignore lint/a11y/noNoninteractiveTabindex: tabpanel per WAI-ARIA tabs pattern
    tabindex={0}
    hidden={props.selected !== props.tab}
  >
    {props.children}
  </section>
);
