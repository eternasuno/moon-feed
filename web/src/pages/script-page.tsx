import { useParams } from '@solidjs/router';
import { createEffect, createMemo, createUniqueId, Show } from 'solid-js';
import { ApiError, getSettings } from '../api/client';
import { list } from '../api/feeds';
import { get } from '../api/scripts';
import { AsyncBoundary, ErrorAlert } from '../components/feedback';
import { Icon } from '../components/icons';
import { DeleteScript } from '../components/script/delete-script';
import { RunHistory } from '../components/script/run-history';
import { ScriptDocs } from '../components/script/script-docs';
import { ScriptHeader } from '../components/script/script-header';
import { ScriptSettings } from '../components/script/script-settings';
import { ScriptLogs, TrialOutput } from '../components/script/script-trial';
import {
  useWorkspace,
  type Workspace,
  type WorkspaceProps,
} from '../components/script/use-workspace';
import {
  useWorkspaceTabs,
  WorkspacePanel,
  WorkspaceTabs,
} from '../components/script/workspace-tabs';
import { useI18n } from '../i18n';
import { withAbort } from '../resources';

export const ScriptPage = () => {
  const params = useParams<{ id?: string }>();

  return (
    <Show keyed when={params.id ?? 'new'}>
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

      return withAbort((signal) =>
        Promise.all([
          id === 'new' ? null : get(id, signal),
          list(signal),
          getSettings(signal),
        ])
      );
    },
    { name: 'script workspace data' }
  );

  return (
    <ScriptWorkspace
      id={props.id}
      initial={data()[0]}
      feeds={data()[1]}
      defaults={data()[2]}
    />
  );
};

const ScriptWorkspace = (props: WorkspaceProps) => {
  const workspace = useWorkspace(props);
  const tabs = useWorkspaceTabs();
  const { errors } = workspace;
  const hasCodeError = () => isCodeFieldError(errors.saveError());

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
        hasHistory={Boolean(workspace.saved())}
        onSelect={errors.setTab}
      />
      <WorkspacePanel {...tabs} tab="code" active={errors.tab() === 'code'}>
        <CodePanel workspace={workspace} />
      </WorkspacePanel>
      <WorkspacePanel
        {...tabs}
        tab="settings"
        active={errors.tab() === 'settings'}
      >
        <SettingsPanel
          initial={props.initial}
          feeds={props.feeds}
          defaults={props.defaults}
          workspace={workspace}
        />
      </WorkspacePanel>
      <Show when={workspace.saved()?.id}>
        {(id) => (
          <WorkspacePanel
            {...tabs}
            tab="history"
            active={errors.tab() === 'history'}
          >
            <Show when={errors.tab() === 'history'}>
              <RunHistory scriptId={id()} />
            </Show>
          </WorkspacePanel>
        )}
      </Show>
    </form>
  );
};

const SettingsPanel = (
  props: Omit<WorkspaceProps, 'id'> & { workspace: Workspace }
) => (
  <fieldset
    class="grid w-full max-w-3xl gap-5"
    disabled={props.workspace.blocked()}
  >
    <ScriptSettings
      initial={props.initial}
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

const isCodeFieldError = (error: unknown) =>
  error instanceof ApiError && error.field === 'code';

const CodePanel = (props: { workspace: Workspace }) => {
  const errorId = createUniqueId();
  const codeError = () => {
    const error = props.workspace.errors.saveError();

    return isCodeFieldError(error) ? error : null;
  };
  useCodeErrorDescription(
    () => props.workspace.editor.editor()?.view.contentDOM,
    codeError,
    errorId
  );

  return (
    <div class="@container min-w-0">
      <div class="grid min-w-0 gap-4 @5xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)] @5xl:items-start">
        <div class="grid min-w-0 gap-3">
          <div class="min-w-0 overflow-hidden rounded-box border border-base-300 bg-base-100">
            <CodeToolbar workspace={props.workspace} />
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
        </div>
        <RunOutput workspace={props.workspace} />
      </div>
    </div>
  );
};

const RunOutput = (props: { workspace: Workspace }) => {
  const { t } = useI18n();
  const preview = () => props.workspace.preview;

  return (
    <div class="grid min-w-0 gap-4">
      <Show
        when={preview().result() || preview().error()}
        fallback={
          <p class="rounded-box border border-dashed border-base-300 bg-base-100 p-6 text-center text-sm text-base-content/70">
            {t('script.trialHint')}
          </p>
        }
      >
        <TrialOutput result={preview().result()} error={preview().error()} />
      </Show>
      <Show when={props.workspace.saved()}>
        {(script) => (
          <div class="rounded-box border border-base-300 bg-base-100 p-4 sm:p-5">
            <ScriptLogs label="script.lastLogs" logs={script().last_logs} />
          </div>
        )}
      </Show>
    </div>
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

const CodeToolbar = (props: { workspace: Workspace }) => {
  const { t } = useI18n();
  const pending = () => props.workspace.preview.pending();

  return (
    <div class="flex flex-wrap items-center gap-2 border-b border-base-300 bg-base-200/60 px-3 py-2">
      <span class="me-auto text-sm font-medium text-base-content/70">
        {t('script.editor')}
      </span>
      <span role="status" class="text-sm text-base-content/70">
        <Show when={pending()}>{t('script.trialPending')}</Show>
      </span>
      <ScriptDocs disabled={props.workspace.blocked()} />
      <button
        type="button"
        class="btn btn-primary btn-sm"
        disabled={
          props.workspace.blocked() ||
          pending() ||
          !props.workspace.editor.editor()
        }
        aria-busy={pending() ? 'true' : 'false'}
        onClick={props.workspace.actions.trial}
      >
        <Icon name="code" />
        {t('script.trial')}
      </button>
    </div>
  );
};
