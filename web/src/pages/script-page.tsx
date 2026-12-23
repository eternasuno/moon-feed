import { useParams } from '@solidjs/router';
import { createMemo, Show } from 'solid-js';
import { getSettings } from '../api/client';
import { list } from '../api/feeds';
import { get } from '../api/scripts';
import type { ScriptDetail } from '../api/types';
import { AsyncBoundary } from '../components/feedback';
import { CodePanel, RunOutput } from '../components/script/code-panel';
import { DeleteScript } from '../components/script/delete-script';
import { LeaveDialog, useLeaveGuard } from '../components/script/leave-dialog';
import { RunHistory } from '../components/script/run-history';
import { ScriptCache } from '../components/script/script-cache';
import { ScriptHeader } from '../components/script/script-header';
import { ScriptSettings } from '../components/script/script-settings';
import {
  useWorkspace,
  type Workspace,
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

  return (
    <form
      ref={(form) => {
        workspace.refs.form = form;
      }}
      class="flex min-w-0 flex-1 flex-col tabular-nums workbench:min-h-0"
      novalidate
      onSubmit={workspace.actions.save}
      onInput={workspace.onFieldEdit}
      onChange={workspace.onFieldEdit}
    >
      <ScriptHeader workspace={workspace} />
      <LeaveDialog guard={guard} />
      <div class="grid min-w-0 flex-1 workbench:min-h-0 workbench:grid-cols-[minmax(0,3fr)_minmax(24rem,2fr)] workbench:grid-rows-[minmax(0,1fr)]">
        <CodePanel workspace={workspace} />
        <Inspector {...props} workspace={workspace} onDeleted={guard.discard} />
      </div>
    </form>
  );
};

const Inspector = (
  props: WorkspaceProps & { workspace: Workspace; onDeleted: () => void }
) => {
  const tabs = useWorkspaceTabs();
  const { errors, saved, blocked } = props.workspace;

  return (
    <div class="flex min-w-0 flex-col border-t border-base-300 bg-base-100 workbench:min-h-0 workbench:border-t-0 workbench:border-s">
      <WorkspaceTabs
        {...tabs}
        selected={errors.tab()}
        onSelect={errors.setTab}
      />
      <WorkspacePanel {...tabs} tab="preview" selected={errors.tab()}>
        <RunOutput workspace={props.workspace} />
      </WorkspacePanel>
      <WorkspacePanel {...tabs} tab="settings" selected={errors.tab()}>
        <fieldset class="grid min-w-0 gap-5" disabled={blocked()}>
          <ScriptSettings
            initial={props.initial}
            defaults={props.defaults}
            error={errors.fieldError()}
          />
          <DeleteScript
            script={saved()}
            disabled={blocked()}
            onDeleted={props.onDeleted}
          />
        </fieldset>
      </WorkspacePanel>
      <SavedPanels
        tabs={tabs}
        active={errors.tab()}
        script={saved()}
        defaultLimit={props.defaults.default_cache_mib}
      />
    </div>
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
