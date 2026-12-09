import { createUniqueId, type ParentProps } from 'solid-js';
import { useI18n } from '../../i18n';
import { TabList } from '../tab-list';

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

  return (
    <TabList
      tabs={
        props.hasHistory
          ? ['code', 'settings', 'history']
          : ['code', 'settings']
      }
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
      active: boolean;
    }
  >
) => (
  <section
    role="tabpanel"
    id={props.panelId(props.tab)}
    aria-labelledby={props.tabId(props.tab)}
    // biome-ignore lint/a11y/noNoninteractiveTabindex: tabpanel per WAI-ARIA tabs pattern
    tabindex={0}
    hidden={!props.active}
  >
    {props.children}
  </section>
);
