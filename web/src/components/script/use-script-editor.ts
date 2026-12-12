import { Transaction } from '@codemirror/state';
import { createEffect, createMemo, createSignal, onSettled } from 'solid-js';
import { useI18n } from '../../i18n';
import { createLuaEditor } from './code-mirror';
import { createDraft } from './draft';

type EditorOptions = Parameters<typeof createLuaEditor>[0];

const normalizeCode = (code: string) => code.replace(/\r\n?/g, '\n');

const replaceSavedCode = (
  view: ReturnType<typeof createLuaEditor>['view'],
  code: string
) => {
  view.dispatch({
    changes: { from: 0, to: view.state.doc.length, insert: code },
    annotations: [
      Transaction.userEvent.of('sync.savedCode'),
      Transaction.addToHistory.of(false),
    ],
  });
};

const readPendingCode = (
  draft: ReturnType<typeof createDraft>,
  saved: string,
  copiedCode: string | undefined
) => {
  if (copiedCode !== undefined) {
    const pending = normalizeCode(copiedCode);
    draft.write(pending === saved ? null : pending);
    return pending;
  }

  const stored = draft.read();
  const pending = normalizeCode(stored ?? saved);
  if (stored !== null && pending === saved) draft.write(null);
  return pending;
};

const reconcileSavedCode = (
  view: ReturnType<typeof createLuaEditor>['view'],
  draft: ReturnType<typeof createDraft>,
  saved: string,
  code: string
) => {
  const next = normalizeCode(code);
  if (next === saved) return saved;

  const current = view.state.doc.toString();
  if (current === saved) {
    replaceSavedCode(view, next);
  } else {
    draft.write(current === next ? null : current);
  }
  return next;
};

const attachDraftCleanup = (
  view: ReturnType<typeof createLuaEditor>['view'],
  flushDraft: () => void
) => {
  window.addEventListener('pagehide', flushDraft);
  return () => {
    window.removeEventListener('pagehide', flushDraft);
    flushDraft();
    view.destroy();
  };
};

const mountEditor = (
  options: EditorOptions,
  id: string,
  copiedCode: string | undefined
) => {
  let saved = normalizeCode(options.code);
  let draft = createDraft(id);
  let draftId = id;
  const pending = readPendingCode(draft, saved, copiedCode);

  const editor = createLuaEditor({
    ...options,
    code: pending,
    onChange: (code, fromSavedCode) => {
      if (!fromSavedCode) draft.schedule(code === saved ? null : code);

      options.onChange(code, fromSavedCode);
    },
  });
  const text = () => editor.view.state.doc.toString();
  const destroy = attachDraftCleanup(editor.view, () => draft.flush());

  return {
    ...editor,
    text,
    clearDraft: () => draft.write(null),
    commit: (code: string, idAfterSave: string) => {
      saved = normalizeCode(code);
      const current = text();
      const unsaved = current === saved ? null : current;
      if (idAfterSave !== draftId) {
        draft.write(null);
        draft = createDraft(idAfterSave);
        draftId = idAfterSave;
      }

      draft.write(unsaved);
    },
    reconcileSavedCode: (code: string) => {
      saved = reconcileSavedCode(editor.view, draft, saved, code);
    },
    destroy,
  };
};

export type ScriptEditorSession = ReturnType<typeof mountEditor>;

export const useScriptEditor = (options: {
  parent: () => HTMLElement | undefined;
  id: () => string;
  initial: () => string;
  copied: () => string | undefined;
  onEdit: () => void;
}) => {
  const { t, locale } = useI18n();
  const language = () => ({ label: t('script.editor'), locale: locale() });
  const [editor, setEditor] = createSignal<ScriptEditorSession | undefined>(
    undefined,
    { name: 'script editor' }
  );
  const savedCode = createMemo(() => normalizeCode(options.initial()), {
    name: 'normalized saved script code',
  });
  const [code, setCode] = createSignal<string | undefined>(undefined, {
    name: 'script draft code',
  });
  onSettled(() => {
    const parent = options.parent();
    if (!parent) return;

    const session = mountEditor(
      {
        parent,
        code: options.initial(),
        language: language(),
        onChange: (value, fromSavedCode) => {
          setCode(value);
          if (!fromSavedCode) options.onEdit();
        },
      },
      options.id(),
      options.copied()
    );
    setEditor(session);
    setCode(session.text());

    return session.destroy;
  });
  createEffect(
    () => ({ editor: editor(), language: language() }),
    (state) => state.editor?.localize(state.language),
    { name: 'script editor language' }
  );

  return {
    editor,
    dirty: () => code() !== undefined && code() !== savedCode(),
  };
};
