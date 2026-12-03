import { useParams } from '@solidjs/router';
import { createMemo, createSignal, Show } from 'solid-js';
import { getSettings } from '../api/client';
import { list } from '../api/feeds';
import { get } from '../api/scripts';
import type {
  Feed,
  ScriptDetail,
  ScriptInput,
  Settings,
  TrialRequest,
} from '../api/types';
import { AsyncBoundary, ErrorAlert } from '../components/feedback';
import { fieldError } from '../components/form-fields';
import { highlightScriptError } from '../components/script/code-mirror';
import { DeleteScript } from '../components/script/delete-script';
import { RunHistory } from '../components/script/run-history';
import { ScriptDocs } from '../components/script/script-docs';
import { ScriptHeader } from '../components/script/script-header';
import { ScriptSettings } from '../components/script/script-settings';
import {
  ScriptLogs,
  TrialOutput,
  useScriptTrial,
} from '../components/script/script-trial';
import { useScriptEditor } from '../components/script/use-script-editor';
import {
  useScriptSave,
  useScriptStatus,
} from '../components/script/use-script-save';
import { useI18n } from '../i18n';
import { withAbort } from '../resources';

export const ScriptPage = () => {
  const params = useParams<{ id?: string }>();

  return (
    <Show when={params.id ?? 'new'} keyed>
      {(id) => (
        <AsyncBoundary>
          <LoadedScript id={id} />
        </AsyncBoundary>
      )}
    </Show>
  );
};

const LoadedScript = (props: { id: string }) => {
  const script = createMemo(
    () => {
      const id = props.id;

      return id === 'new' ? null : withAbort((signal) => get(id, signal));
    },
    { name: 'script details' }
  );
  const feeds = createMemo(() => withAbort(list), {
    name: 'script feeds',
  });
  const settings = createMemo(() => withAbort(getSettings), {
    name: 'script global settings',
  });

  return (
    <ScriptWorkspace
      id={props.id}
      initial={script()}
      feeds={feeds()}
      defaults={settings()}
    />
  );
};

const readOverride = (data: FormData, field: string) => {
  const value = data.get(field);

  return value === null ? null : Number(value);
};

const readTrialInput = (
  form: HTMLFormElement,
  code: string,
  scriptId?: string
): TrialRequest => {
  const data = new FormData(form);
  const timeout = readOverride(data, 'timeout_sec');
  const memory = readOverride(data, 'memory_mib');

  return {
    ...(scriptId ? { script_id: scriptId } : {}),
    code,
    feed_ids: data.getAll('feed_ids').map(String),
    ...(timeout === null ? {} : { timeout_sec: timeout }),
    ...(memory === null ? {} : { memory_mib: memory }),
  };
};

const readScriptInput = (form: HTMLFormElement, code: string): ScriptInput => {
  const data = new FormData(form);

  return {
    name: String(data.get('name') ?? '').trim(),
    code,
    interval_min: readOverride(data, 'interval_min'),
    timeout_sec: readOverride(data, 'timeout_sec'),
    memory_mib: readOverride(data, 'memory_mib'),
    cache_mib: readOverride(data, 'cache_mib'),
    feed_ids: data.getAll('feed_ids').map(String),
  };
};

type WorkspaceProps = {
  id: string;
  initial: ScriptDetail | null;
  feeds: Array<Feed>;
  defaults: Settings;
};

const useScriptWorkspace = (props: WorkspaceProps) => {
  let form: HTMLFormElement | undefined;
  let parent: HTMLElement | undefined;
  const [saved, setSaved] = createSignal(() => props.initial, {
    name: 'saved script',
  });
  const mutation = useScriptSave(setSaved);
  const status = useScriptStatus(setSaved);
  const busy = () => mutation.saving() || status.pending();
  const { editor, dirty } = useScriptEditor({
    parent: () => parent,
    id: () => props.id,
    initial: () => saved()?.code ?? '',
    onSave: () => form?.requestSubmit(),
  });
  const preview = useScriptTrial((code, message) => {
    const session = editor();
    if (session?.text() === code) highlightScriptError(session.view, message);
  });

  return {
    saved,
    saving: busy,
    error: mutation.error,
    status,
    editor,
    dirty,
    preview,
    formRef: (element: HTMLFormElement) => {
      form = element;
    },
    editorRef: (element: HTMLElement) => {
      parent = element;
    },
    save: (element: HTMLFormElement) => {
      const session = editor();
      if (session && !busy())
        void mutation.save(
          saved()?.id,
          readScriptInput(element, session.text()),
          session
        );
    },
    trial: () => {
      const session = editor();
      const requestPending = busy() || preview.pending();
      if (!form || !session || requestPending) return;

      void preview.run(readTrialInput(form, session.text(), saved()?.id));
    },
  };
};

const ScriptWorkspace = (props: WorkspaceProps) => {
  const workspace = useScriptWorkspace(props);

  return (
    <div class="grid gap-6">
      <ScriptHeader
        script={workspace.saved()}
        saving={workspace.saving()}
        error={workspace.status.error()}
        onStatusChange={(script) => {
          if (!workspace.saving()) void workspace.status.toggleStatus(script);
        }}
      />
      <ScriptForm
        workspace={workspace}
        initial={props.initial}
        feeds={props.feeds}
        defaults={props.defaults}
      />
      <Show when={workspace.saved()}>
        {(script) => <RunHistory scriptId={script().id} />}
      </Show>
    </div>
  );
};

type Workspace = ReturnType<typeof useScriptWorkspace>;

const ScriptForm = (props: {
  workspace: Workspace;
  initial: ScriptDetail | null;
  feeds: Array<Feed>;
  defaults: Settings;
}) => (
  <form
    ref={props.workspace.formRef}
    class="grid min-w-0 gap-4"
    onSubmit={(event) => {
      event.preventDefault();
      props.workspace.save(event.currentTarget);
    }}
  >
    <ScriptSettings
      script={props.initial}
      feeds={props.feeds}
      defaults={props.defaults}
      error={props.workspace.error()}
      saving={props.workspace.saving()}
    >
      <Show when={props.workspace.saved()}>
        {(script) => (
          <DeleteScript
            script={script()}
            onDeleted={() => props.workspace.editor()?.clearDraft()}
          />
        )}
      </Show>
    </ScriptSettings>
    <EditorPanel workspace={props.workspace} />
    <TrialOutput
      result={props.workspace.preview.result()}
      error={props.workspace.preview.error()}
    />
  </form>
);

const EditorPanel = (props: { workspace: Workspace }) => {
  const { t } = useI18n();
  const scriptError = () => {
    const error = props.workspace.error();
    const settingsFields = [
      'name',
      'interval_min',
      'timeout_sec',
      'memory_mib',
      'cache_mib',
      'feed_ids',
    ];

    return settingsFields.some((field) => fieldError(error, field))
      ? null
      : error;
  };

  return (
    <section class="grid min-w-0 gap-3 rounded-box border border-base-300 bg-base-100 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="font-semibold">{t('script.editor')}</h2>
        <ScriptDocs />
      </div>
      <div
        class="overflow-hidden rounded-box border border-base-300"
        ref={props.workspace.editorRef}
      />
      <Show when={props.workspace.dirty()}>
        <p role="status" class="text-sm text-warning">
          {t('script.draft')}
        </p>
      </Show>
      <Show when={scriptError()}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
      <ScriptActions workspace={props.workspace} />
      <Show when={props.workspace.saved()}>
        {(script) => (
          <ScriptLogs label="script.lastLogs" logs={script().last_logs} />
        )}
      </Show>
    </section>
  );
};

const ScriptActions = (props: { workspace: Workspace }) => {
  const { t } = useI18n();
  const disabled = () => props.workspace.saving() || !props.workspace.editor();

  return (
    <div class="flex flex-wrap items-center gap-2">
      <button type="submit" class="btn btn-primary" disabled={disabled()}>
        {t(props.workspace.saving() ? 'script.saving' : 'script.save')}
      </button>
      <button
        type="button"
        class="btn"
        disabled={disabled() || props.workspace.preview.pending()}
        onClick={() => props.workspace.trial()}
      >
        {t('script.trial')}
      </button>
      <Show when={props.workspace.preview.pending()}>
        <p role="status" class="text-sm">
          {t('script.trialPending')}
        </p>
      </Show>
    </div>
  );
};
