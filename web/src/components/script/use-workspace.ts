import { createEffect, createSignal, flush, onSettled } from 'solid-js';
import type {
  Feed,
  ScriptDetail,
  Settings,
  TrialRequest,
} from '../../api/types';
import { useI18n } from '../../i18n';
import { fieldError } from '../form-fields';
import { highlightScriptError } from './code-mirror';
import { useScriptTrial, withEditedNote } from './script-trial';
import { settingsField } from './settings-fields';
import type { Submission } from './submission-lines';
import { type ScriptEditorSession, useScriptEditor } from './use-script-editor';
import { useScriptSave } from './use-script-save';
import { createWorkspaceActions } from './workspace-actions';
import type { WorkspaceTab } from './workspace-tabs';

export type WorkspaceProps = {
  id: string;
  initial: ScriptDetail;
  feeds: Array<Feed>;
  defaults: Settings;
};

const focusField = (form: HTMLFormElement, name: string) => {
  form
    .querySelector<HTMLElement>(
      `[name="${name}"]:enabled, [data-field="${name}"]`
    )
    ?.focus();
};

type WorkspaceRefs = {
  form?: HTMLFormElement;
  editorHost?: HTMLElement;
  drawer?: HTMLDialogElement;
  revealFeeds?: () => void;
};

export const useEditorErrors = (refs: WorkspaceRefs) => {
  const [tab, setTab] = createSignal<WorkspaceTab>('edit', {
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
  const reveal = (
    target: 'settings' | 'header' | 'edit' | 'feeds',
    focus: () => void
  ) => {
    if (target === 'settings') {
      if (!refs.drawer?.open) refs.drawer?.showModal();
    } else {
      refs.drawer?.close();
    }
    if (target === 'edit' || target === 'feeds') setTab('edit');

    flush();
    if (target === 'feeds') refs.revealFeeds?.();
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
  const refs: WorkspaceRefs = {};
  const form = () => refs.form;
  const [saved, setSaved] = createSignal(() => props.initial, {
    name: 'saved script',
  });
  const errors = useEditorErrors(refs);
  const [dirty, setDirty] = createSignal(false);
  const onEdit = () => {
    setDirty(true);
    errors.clear();
  };
  const editor = useScriptEditor({
    parent: () => refs.editorHost,
    id: () => props.id,
    initial: () => saved().code,
    onEdit,
  });
  const reportError = createErrorReporter(errors, editor, form);
  const mutation = useScriptSave(
    (script) => {
      setSaved(script);
      setDirty(false);
    },
    createSaveErrorReporter(errors, reportError, refs)
  );
  const blocked = mutation.saving;
  useEditorAvailability(editor.editor, blocked);
  const preview = useScriptTrial(createTrialErrorReporter(reportError, form));
  const state = { editor, mutation, preview, saved, blocked, form, errors };
  const actions = createWorkspaceActions(state);
  useSaveShortcut(() => form()?.requestSubmit());

  return {
    ...state,
    get feeds() {
      return props.feeds;
    },
    get defaultMaxItems() {
      return props.defaults.default_max_items;
    },
    dirty,
    onFieldEdit: onEdit,
    actions,
    refs,
    openSettings: openDrawer(refs),
  };
};

const openDrawer =
  (refs: WorkspaceRefs) => (button: HTMLButtonElement, field?: 'status') => {
    button.focus();
    refs.drawer?.showModal();
    if (field && refs.form) focusField(refs.form, field);
  };

const useEditorAvailability = (
  editor: ReturnType<typeof useScriptEditor>['editor'],
  blocked: () => boolean
) => {
  createEffect(
    () => ({ editor: editor(), disabled: blocked() }),
    ({ editor, disabled }) => editor?.setDisabled(disabled),
    { name: 'script editor availability' }
  );
};

const useSaveShortcut = (save: () => void) => {
  onSettled(() => {
    const shortcut = (event: KeyboardEvent) => {
      const saves =
        (event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's';
      if (
        !saves ||
        document.querySelector('dialog[open]:not([data-settings-drawer])')
      )
        return;

      event.preventDefault();
      save();
    };
    window.addEventListener('keydown', shortcut);

    return () => window.removeEventListener('keydown', shortcut);
  });
};

type WorkspaceErrors = ReturnType<typeof useEditorErrors>;

const createErrorReporter =
  (
    errors: WorkspaceErrors,
    editor: ReturnType<typeof useScriptEditor>,
    form: () => HTMLFormElement | undefined
  ) =>
  (kind: Submission, error: unknown, staleFeeds = false) => {
    const session = editor.editor();
    if (session) highlightScriptError(session.view, null);
    if (staleFeeds) return;
    const destination = settingsField(error);
    const element = form();
    if (destination && element) {
      errors.setFieldError(error);
      errors.reveal(destination.target, () =>
        focusField(element, destination.field)
      );
      return 'field';
    }
    if (!session) return;

    return revealEditorError(errors, session, kind, error);
  };

const revealEditorError = (
  errors: WorkspaceErrors,
  session: ScriptEditorSession,
  kind: Submission,
  error: unknown
) => {
  const line = session.resolveLine(kind, error);
  if (line === 'deleted') return 'deleted';
  if (typeof line !== 'number') {
    if (kind === 'save' && fieldError(error, 'code')) {
      errors.reveal('edit', () => session.view.focus());
      return 'editor';
    }
    return;
  }
  if (kind === 'trial') highlightScriptError(session.view, line);
  else
    errors.reveal('edit', () => {
      highlightScriptError(session.view, line);
      session.view.focus();
    });
  return 'marked';
};

const createSaveErrorReporter = (
  errors: WorkspaceErrors,
  reportError: ReturnType<typeof createErrorReporter>,
  refs: WorkspaceRefs
) => {
  const { t } = useI18n();
  return (_code: string, error: unknown) => {
    errors.clear();
    if (!error) return;
    const target = reportError('save', error);
    if (target === 'field') return;

    errors.setSaveError(
      target === 'deleted'
        ? withEditedNote(error, t('script.lineEdited'))
        : error
    );
    if (target === 'marked' || target === 'editor') return;
    revealSaveAlert(errors, refs, error);
  };
};

const revealSaveAlert = (
  errors: WorkspaceErrors,
  refs: WorkspaceRefs,
  error: unknown
) => {
  errors.reveal(fieldError(error, 'code') ? 'edit' : 'header', () =>
    refs.form?.querySelector<HTMLElement>('[data-save-error]')?.focus()
  );
};

const createTrialErrorReporter =
  (
    reportError: ReturnType<typeof createErrorReporter>,
    form: () => HTMLFormElement | undefined
  ) =>
  (input: TrialRequest, error: unknown) => {
    if (fieldError(error, 'feed_ids')) {
      const selected = form()?.querySelectorAll<HTMLInputElement>(
        'input[name="feed_ids"]:checked'
      );
      const trialFeedIds = new Set(input.feed_ids);
      const selectionMatches =
        selected?.length === input.feed_ids.length &&
        Array.from(selected).every(({ value }) => trialFeedIds.has(value));
      if (!selectionMatches) {
        reportError('trial', error, true);
        return;
      }
    }

    const target = reportError('trial', error);
    return target === 'editor' ? undefined : target;
  };

export type Workspace = ReturnType<typeof useWorkspace>;
