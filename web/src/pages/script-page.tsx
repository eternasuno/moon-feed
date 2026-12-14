import { useParams, useSearchParams } from '@solidjs/router';
import { createMemo, Show } from 'solid-js';
import { getSettings } from '../api/client';
import { list } from '../api/feeds';
import { get } from '../api/scripts';
import type { ScriptDetail } from '../api/types';
import { AsyncBoundary, ErrorAlert } from '../components/feedback';
import { fieldError } from '../components/form-fields';
import { CodePanel } from '../components/script/code-panel';
import { DeleteScript } from '../components/script/delete-script';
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
  const params = useParams<{ id?: string }>();
  const [search] = useSearchParams();
  const route = createMemo(
    () => {
      const id = params.id;
      const from = id === undefined ? search.from : undefined;
      return {
        id: id ?? 'new',
        from: typeof from === 'string' && from.length > 0 ? from : undefined,
      };
    },
    {
      name: 'script workspace route',
      equals: (a, b) => a.id === b.id && a.from === b.from,
    }
  );

  return (
    <Show keyed when={route()}>
      {({ id, from }) => (
        <AsyncBoundary>
          <LoadedScript id={id} from={from} />
        </AsyncBoundary>
      )}
    </Show>
  );
};

const LoadedScript = (props: { id: string; from?: string }) => {
  const data = createMemo(
    () => {
      const id = props.id;
      const from = props.from;

      return withAbort(async (signal) => {
        const [initial, feeds, defaults, source] = await Promise.all([
          id === 'new' ? null : get(id, signal),
          list(signal),
          getSettings(signal),
          from ? get(from, signal) : null,
        ]);
        const template: ScriptDetail | null = source
          ? { ...source, name: '' }
          : null;
        return { initial, feeds, defaults, template };
      });
    },
    { name: 'script workspace data' }
  );

  return (
    <ScriptWorkspace
      id={props.id}
      initial={data().initial}
      template={data().template}
      feeds={data().feeds}
      defaults={data().defaults}
    />
  );
};

const ScriptWorkspace = (props: WorkspaceProps) => {
  const workspace = useWorkspace(props);
  const tabs = useWorkspaceTabs();
  const { errors } = workspace;
  const hasCodeError = () => fieldError(errors.saveError(), 'code');

  return (
    <form
      ref={(form) => {
        workspace.refs.form = form;
      }}
      class="grid min-w-0 gap-6"
      novalidate
      onSubmit={workspace.actions.save}
      onInput={errors.clear}
    >
      <ScriptHeader
        script={workspace.saved()}
        saving={workspace.mutation.saving()}
        blocked={workspace.blocked() || !workspace.editor.editor()}
        dirty={workspace.editor.dirty()}
        onStatusChange={(script) => void workspace.status.toggleStatus(script)}
      />
      <Show when={workspace.status.error()}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
      <Show when={hasCodeError() ? null : errors.saveError()}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
      <WorkspaceTabs
        {...tabs}
        selected={errors.tab()}
        saved={Boolean(workspace.saved())}
        onSelect={errors.setTab}
      />
      <WorkspacePanel {...tabs} tab="code" selected={errors.tab()}>
        <CodePanel workspace={workspace} />
      </WorkspacePanel>
      <WorkspacePanel {...tabs} tab="settings" selected={errors.tab()}>
        <SettingsPanel {...props} workspace={workspace} />
      </WorkspacePanel>
      <Show when={workspace.saved()}>
        {(script) => (
          <SavedPanels
            tabs={tabs}
            active={errors.tab()}
            script={script()}
            defaultLimit={props.defaults.default_cache_mib}
          />
        )}
      </Show>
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

const SettingsPanel = (
  props: Omit<WorkspaceProps, 'id'> & { workspace: Workspace }
) => (
  <fieldset
    class="grid w-full max-w-4xl gap-5"
    disabled={props.workspace.blocked()}
  >
    <ScriptSettings
      initial={props.initial ?? props.template}
      feeds={props.feeds}
      defaults={props.defaults}
      error={props.workspace.errors.fieldError()}
    />
    <Show when={props.workspace.saved()}>
      {(script) => (
        <DeleteScript
          script={script()}
          disabled={props.workspace.blocked()}
          onDeleted={() => props.workspace.editor.editor()?.clearDraft()}
        />
      )}
    </Show>
  </fieldset>
);
