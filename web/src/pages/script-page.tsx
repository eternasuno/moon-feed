import { useParams } from '@solidjs/router';
import { createMemo, createSignal, Show } from 'solid-js';
import { getSettings } from '../api/client';
import { get } from '../api/scripts';
import { list } from '../api/subscriptions';
import type { ScriptDetail, ScriptInput, Subscription } from '../api/types';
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
import { useScriptSave } from '../components/script/use-script-save';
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
  const subscriptions = createMemo(() => withAbort(list), {
    name: 'script subscriptions',
  });
  const settings = createMemo(() => withAbort(getSettings), {
    name: 'script global settings',
  });

  return (
    <ScriptWorkspace
      id={props.id}
      initial={script()}
      subscriptions={subscriptions()}
      defaultInterval={settings().default_interval_min}
    />
  );
};

const readTrialInput = (
  form: HTMLFormElement,
  code: string,
  scriptId?: string
) => ({
  ...(scriptId ? { script_id: scriptId } : {}),
  code,
  subscription_ids: new FormData(form).getAll('subscription_ids').map(String),
});

const readScriptInput = (form: HTMLFormElement, code: string): ScriptInput => {
  const data = new FormData(form);
  const interval = data.get('interval_min');

  return {
    name: String(data.get('name') ?? '').trim(),
    code,
    interval_min: interval === null ? null : Number(interval),
    subscription_ids: data.getAll('subscription_ids').map(String),
  };
};

type WorkspaceProps = {
  id: string;
  initial: ScriptDetail | null;
  subscriptions: Array<Subscription>;
  defaultInterval: number;
};

const useScriptWorkspace = (props: WorkspaceProps) => {
  let form: HTMLFormElement | undefined;
  let parent: HTMLElement | undefined;
  const [saved, setSaved] = createSignal(() => props.initial, {
    name: 'saved script',
  });
  const { saving, error, save } = useScriptSave(setSaved);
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
    saving,
    error,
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
      if (session && !saving())
        void save(
          saved()?.id,
          readScriptInput(element, session.text()),
          session
        );
    },
    trial: () => {
      const session = editor();
      const requestPending = saving() || preview.pending();
      if (!form || !session || requestPending) return;

      void preview.run(readTrialInput(form, session.text(), saved()?.id));
    },
  };
};

const ScriptWorkspace = (props: WorkspaceProps) => {
  const workspace = useScriptWorkspace(props);

  return (
    <div class="grid gap-6">
      <ScriptHeader script={workspace.saved()} />
      <ScriptForm
        workspace={workspace}
        initial={props.initial}
        subscriptions={props.subscriptions}
        defaultInterval={props.defaultInterval}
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
  subscriptions: Array<Subscription>;
  defaultInterval: number;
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
      subscriptions={props.subscriptions}
      defaultInterval={props.defaultInterval}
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
    const settingsFields = ['name', 'interval_min', 'subscription_ids'];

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
