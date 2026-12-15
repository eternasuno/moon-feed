import { useParams } from '@solidjs/router';
import { createMemo, Show } from 'solid-js';
import { getSettings } from '../api/client';
import { list } from '../api/feeds';
import { get } from '../api/scripts';
import type { ScriptDetail } from '../api/types';
import { AsyncBoundary } from '../components/feedback';
import { CodePanel } from '../components/script/code-panel';
import { LeaveDialog, useLeaveGuard } from '../components/script/leave-dialog';
import { RunHistory } from '../components/script/run-history';
import { ScriptCache } from '../components/script/script-cache';
import { ScriptHeader } from '../components/script/script-header';
import { SettingsDrawer } from '../components/script/settings-drawer';
import {
  useWorkspace,
  type WorkspaceProps,
} from '../components/script/use-workspace';
import {
  useWorkspaceTabs,
  WorkspacePanel,
  type WorkspaceTab,
  WorkspaceTabs,
} from '../components/script/workspace-tabs';
import { withAbort } from '../resources';

export const ScriptPage = () => {
  const params = useParams<{ id: string }>();

  return (
    <Show keyed when={params.id}>
      {(id) => (
        <AsyncBoundary>
          <LoadedScript id={id} />
        </AsyncBoundary>
      )}
    </Show>
  );
};

const LoadedScript = (props: { id: string }) => {
  const data = createMemo(
    () => {
      const id = props.id;

      return withAbort(async (signal) => {
        const [initial, feeds, defaults] = await Promise.all([
          get(id, signal),
          list(signal),
          getSettings(signal),
        ]);
        return { initial, feeds, defaults };
      });
    },
    { name: 'script workspace data' }
  );

  return (
    <ScriptWorkspace
      id={props.id}
      initial={data().initial}
      feeds={data().feeds}
      defaults={data().defaults}
    />
  );
};

const ScriptWorkspace = (props: WorkspaceProps) => {
  const workspace = useWorkspace(props);
  const guard = useLeaveGuard(workspace);
  const tabs = useWorkspaceTabs();
  const { errors } = workspace;

  return (
    <form
      ref={(form) => {
        workspace.refs.form = form;
      }}
      class="grid min-w-0 gap-6"
      novalidate
      onSubmit={workspace.actions.save}
      onInput={workspace.onFieldEdit}
      onChange={workspace.onFieldEdit}
    >
      <ScriptHeader workspace={workspace} />
      <LeaveDialog guard={guard} />
      <SettingsDrawer
        {...props}
        workspace={workspace}
        onDeleted={guard.discard}
      />
      <WorkspaceTabs
        {...tabs}
        selected={errors.tab()}
        onSelect={errors.setTab}
      />
      <WorkspacePanel {...tabs} tab="edit" selected={errors.tab()}>
        <CodePanel workspace={workspace} />
      </WorkspacePanel>
      <SavedPanels
        tabs={tabs}
        active={errors.tab()}
        script={workspace.saved()}
        defaultLimit={props.defaults.default_cache_mib}
      />
    </form>
  );
};

const SavedPanels = (props: {
  tabs: ReturnType<typeof useWorkspaceTabs>;
  active: WorkspaceTab;
  script: ScriptDetail;
  defaultLimit: number;
}) => (
  <>
    <WorkspacePanel {...props.tabs} tab="history" selected={props.active}>
      <Show when={props.active === 'history'}>
        <RunHistory scriptId={props.script.id} />
      </Show>
    </WorkspacePanel>
    <WorkspacePanel {...props.tabs} tab="cache" selected={props.active}>
      <Show when={props.active === 'cache'}>
        <ScriptCache
          scriptId={props.script.id}
          limit={props.script.cache_mib ?? props.defaultLimit}
        />
      </Show>
    </WorkspacePanel>
  </>
);
