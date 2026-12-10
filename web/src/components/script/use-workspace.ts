import { createEffect, createSignal, flush, onSettled } from 'solid-js';
import { ApiError } from '../../api/client';
import type {
  Feed,
  ScriptDetail,
  ScriptInput,
  Settings,
  TrialRequest,
} from '../../api/types';
import { readOptionalNumber } from '../form-fields';
import { highlightScriptError, scriptErrorLine } from './code-mirror';
import { useScriptTrial } from './script-trial';
import { settingsField } from './settings-fields';
import { useScriptEditor } from './use-script-editor';
import { useScriptSave, useScriptStatus } from './use-script-save';
import type { WorkspaceTab } from './workspace-tabs';

export type WorkspaceProps = {
  id: string;
  initial: ScriptDetail | null;
  template: ScriptDetail | null;
  feeds: Array<Feed>;
  defaults: Settings;
};

const readScriptInput = (data: FormData, code: string): ScriptInput => ({
  name: String(data.get('name') ?? '').trim(),
  code,
  feed_ids: data.getAll('feed_ids').map(String),
  interval_min: readOptionalNumber(data, 'interval_min'),
  timeout_sec: readOptionalNumber(data, 'timeout_sec'),
  memory_mib: readOptionalNumber(data, 'memory_mib'),
  cache_mib: readOptionalNumber(data, 'cache_mib'),
  auth_required: data.has('auth_required'),
});

const focusField = (form: HTMLFormElement, name: string) => {
  const input = form.querySelector<HTMLElement>(
    `[name="${name}"]:enabled, [data-field="${name}"]:not(input)`
  );
  const fallback = form.querySelector<HTMLElement>(
    `[data-field="${name}"]:enabled`
  );
  (input ?? fallback)?.focus();
};

const useEditorErrors = () => {
  const [tab, setTab] = createSignal<WorkspaceTab>('code', {
    name: 'workspace tab',
  });
  const [fieldError, setFieldError] = createSignal<unknown>(null, {
    name: 'script settings error',
  });
  const [saveError, setSaveError] = createSignal<unknown>(null, {
    name: 'script save error',
  });
  const clear = () => {
    setFieldError(null);
    setSaveError(null);
  };
  const reveal = (target: WorkspaceTab, focus: () => void) => {
    setTab(target);
    flush();
    focus();
  };

  return {
    tab,
    setTab,
    fieldError,
    setFieldError,
    saveError,
    setSaveError,
    clear,
    reveal,
  };
};

export const useWorkspace = (props: WorkspaceProps) => {
  const refs: { form?: HTMLFormElement; editorHost?: HTMLElement } = {};
  const form = () => refs.form;
  const [saved, setSaved] = createSignal(() => props.initial, {
    name: 'saved script',
  });
  const errors = useEditorErrors();
  const editor = useScriptEditor({
    parent: () => refs.editorHost,
    id: () => props.id,
    initial: () => saved()?.code ?? '',
    copied: () => props.template?.code,
    onEdit: errors.clear,
  });
  const reportError = createErrorReporter(errors, editor, form);
  const mutation = useScriptSave(setSaved, (code, error) => {
    errors.clear();
    if (!reportError(code, error)) errors.setSaveError(error);
  });
  const { status, blocked } = useWorkspaceStatus(
    editor.editor,
    setSaved,
    mutation.saving
  );
  const preview = useScriptTrial(createTrialErrorReporter(reportError, form));
  const actions = createWorkspaceActions({
    editor,
    mutation,
    preview,
    saved,
    blocked,
    form,
    errors,
  });
  useSaveShortcut(() => form()?.requestSubmit());

  return {
    saved,
    errors,
    editor,
    mutation,
    status,
    blocked,
    preview,
    actions,
    refs,
  };
};

const useWorkspaceStatus = (
  editor: ReturnType<typeof useScriptEditor>['editor'],
  setSaved: (script: ScriptDetail) => void,
  saving: () => boolean
) => {
  const status = useScriptStatus((script) => {
    editor()?.reconcileSavedCode(script.code);
    setSaved(script);
  });
  const blocked = () => saving() || status.pending();
  createEffect(
    () => ({ editor: editor(), disabled: blocked() }),
    ({ editor, disabled }) => editor?.setDisabled(disabled),
    { name: 'script editor availability' }
  );

  return { status, blocked };
};

const useSaveShortcut = (save: () => void) => {
  onSettled(() => {
    const shortcut = (event: KeyboardEvent) => {
      const saves =
        (event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's';
      if (!saves || document.querySelector('dialog[open]')) return;

      event.preventDefault();
      save();
    };
    window.addEventListener('keydown', shortcut);

    return () => window.removeEventListener('keydown', shortcut);
  });
};

type WorkspaceErrors = ReturnType<typeof useEditorErrors>;

const isEditorError = (error: unknown, line: number, lines: number) => {
  if (error instanceof ApiError && error.field === 'code') return true;

  return line > 0 && line <= lines;
};

const createErrorReporter =
  (
    errors: WorkspaceErrors,
    editor: ReturnType<typeof useScriptEditor>,
    form: () => HTMLFormElement | undefined
  ) =>
  (code: string, error: unknown) => {
    const field = settingsField(error);
    const element = form();
    if (field && element) {
      errors.setFieldError(error);
      errors.reveal('settings', () => focusField(element, field));

      return true;
    }

    const session = editor.editor();
    if (!session || session.text() !== code) return false;

    const line = scriptErrorLine(error);
    if (isEditorError(error, line, session.view.state.doc.lines)) {
      errors.reveal('code', () => {
        highlightScriptError(session.view, line);
        session.view.focus();
      });
    } else if (!error) {
      highlightScriptError(session.view, NaN);
    }

    return false;
  };

const createTrialErrorReporter =
  (
    reportError: ReturnType<typeof createErrorReporter>,
    form: () => HTMLFormElement | undefined
  ) =>
  (input: TrialRequest, error: unknown) => {
    if (settingsField(error) === 'feed_ids') {
      const selected = form()?.querySelectorAll<HTMLInputElement>(
        'input[name="feed_ids"]:checked'
      );
      const selectionMatches =
        selected?.length === input.feed_ids.length &&
        Array.from(selected).every(({ value }) =>
          input.feed_ids.includes(value)
        );
      if (!selectionMatches) return false;
    }

    return reportError(input.code, error);
  };

type ActionInputs = {
  editor: ReturnType<typeof useScriptEditor>;
  mutation: ReturnType<typeof useScriptSave>;
  preview: ReturnType<typeof useScriptTrial>;
  saved: () => ScriptDetail | null;
  blocked: () => boolean;
  form: () => HTMLFormElement | undefined;
  errors: WorkspaceErrors;
};

const readTrialInput = (
  data: FormData,
  code: string,
  id?: string
): TrialRequest => {
  const timeout = readOptionalNumber(data, 'timeout_sec');
  const memory = readOptionalNumber(data, 'memory_mib');

  return {
    code,
    feed_ids: data.getAll('feed_ids').map(String),
    ...(id ? { script_id: id } : {}),
    ...(timeout === null ? {} : { timeout_sec: timeout }),
    ...(memory === null ? {} : { memory_mib: memory }),
  };
};

const createWorkspaceActions = (state: ActionInputs) => ({
  save: (event: SubmitEvent & { currentTarget: HTMLFormElement }) => {
    if (event.target !== event.currentTarget) return;

    event.preventDefault();
    const session = state.editor.editor();
    const form = event.currentTarget;
    if (!session || state.blocked()) return;

    if (!form.checkValidity()) {
      state.errors.reveal('settings', () => form.reportValidity());

      return;
    }

    void state.mutation.save(
      state.saved()?.id,
      readScriptInput(new FormData(form), session.text()),
      session
    );
  },
  trial: () => {
    const session = state.editor.editor();
    const form = state.form();
    if (!form || !session || state.blocked() || state.preview.pending()) return;

    const invalid = form.querySelector<HTMLInputElement>(
      '[name="timeout_sec"]:invalid, [name="memory_mib"]:invalid'
    );
    if (invalid) {
      state.errors.reveal('settings', () => invalid.reportValidity());

      return;
    }

    state.errors.setFieldError(null);
    void state.preview.run(
      readTrialInput(new FormData(form), session.text(), state.saved()?.id)
    );
  },
});

export type Workspace = ReturnType<typeof useWorkspace>;
