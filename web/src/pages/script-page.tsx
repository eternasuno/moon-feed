import { useParams, useSearchParams } from '@solidjs/router';
import { createEffect, createMemo, createUniqueId, Show } from 'solid-js';
import { getSettings } from '../api/client';
import { list } from '../api/feeds';
import { get } from '../api/scripts';
import type { ScriptDetail } from '../api/types';
import { AsyncBoundary, ErrorAlert } from '../components/feedback';
import { fieldError } from '../components/form-fields';
import { Icon } from '../components/icons';
import { DeleteScript } from '../components/script/delete-script';
import { RunHistory } from '../components/script/run-history';
import { ScriptCache } from '../components/script/script-cache';
import { ScriptDocs } from '../components/script/script-docs';
import { ScriptHeader } from '../components/script/script-header';
import { ScriptLogs } from '../components/script/script-logs';
import { ScriptSettings } from '../components/script/script-settings';
import { TrialOutput } from '../components/script/script-trial';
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
import { useI18n } from '../i18n';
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
  <fieldset class="grid w-full gap-5" disabled={props.workspace.blocked()}>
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

const CodePanel = (props: { workspace: Workspace }) => {
  const errorId = createUniqueId();
  const codeError = () =>
    fieldError(props.workspace.errors.saveError(), 'code');
  useCodeErrorDescription(
    () => props.workspace.editor.editor()?.view.contentDOM,
    codeError,
    errorId
  );

  return (
    <div class="grid min-w-0 gap-4">
      <div class="min-w-0 overflow-hidden rounded-box border border-base-300 bg-base-100 transition-colors focus-within:border-primary/60">
        <div
          ref={(host) => {
            props.workspace.refs.editorHost = host;
          }}
          class="min-w-0"
        />
      </div>
      <Show when={codeError()}>
        {(error) => <ErrorAlert id={errorId} error={error()} />}
      </Show>
      <CodeActions workspace={props.workspace} />
      <RunOutput workspace={props.workspace} />
    </div>
  );
};

const RunOutput = (props: { workspace: Workspace }) => {
  const preview = () => props.workspace.preview;

  return (
    <>
      <TrialOutput result={preview().result()} error={preview().error()} />
      <Show when={props.workspace.saved()}>
        {(script) => (
          <div class="rounded-box border border-base-300 bg-base-100 p-4 sm:p-5">
            <ScriptLogs label="script.lastLogs" logs={script().last_logs} />
          </div>
        )}
      </Show>
    </>
  );
};

const useCodeErrorDescription = (
  getContent: () => HTMLElement | undefined,
  codeError: () => unknown,
  errorId: string
) => {
  createEffect(
    () => ({ content: getContent(), invalid: Boolean(codeError()) }),
    ({ content, invalid }) => {
      if (!content) return;

      if (invalid) {
        content.setAttribute('aria-invalid', 'true');
        content.setAttribute('aria-describedby', errorId);
      } else {
        content.removeAttribute('aria-invalid');
        content.removeAttribute('aria-describedby');
      }
    },
    { name: 'script editor error description' }
  );
};

const CodeActions = (props: { workspace: Workspace }) => {
  const { t } = useI18n();
  const pending = () => props.workspace.preview.pending();

  return (
    <div class="flex flex-wrap items-center gap-2">
      <div class="me-auto">
        <ScriptDocs disabled={props.workspace.blocked()} />
      </div>
      <span role="status" class="text-sm text-base-content/70">
        <Show when={pending()}>{t('script.trialPending')}</Show>
      </span>
      <button
        type="button"
        class="btn btn-primary btn-soft btn-sm"
        disabled={
          props.workspace.blocked() ||
          pending() ||
          !props.workspace.editor.editor()
        }
        aria-busy={pending() ? 'true' : 'false'}
        onClick={props.workspace.actions.trial}
      >
        <Icon name="play" />
        {t('script.trial')}
      </button>
    </div>
  );
};
