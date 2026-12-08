import { Transaction } from '@codemirror/state';
import { createEffect, createSignal, onSettled } from 'solid-js';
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

const mountEditor = (options: EditorOptions, id: string) => {
  let saved = normalizeCode(options.code);
  let draft = createDraft(id);
  let draftId = id;
  const stored = draft.read();
  const pending = normalizeCode(stored ?? saved);
  if (stored !== null && pending === saved) draft.write(null);

  const editor = createLuaEditor({
    ...options,
    code: pending,
    onChange: (code, fromSavedCode) => {
      if (!fromSavedCode) draft.schedule(code === saved ? null : code);

      options.onChange(code, fromSavedCode);
    },
  });
  const text = () => editor.view.state.doc.toString();
  const flushDraft = () => draft.flush();
  window.addEventListener('pagehide', flushDraft);

  return {
    ...editor,
    text,
    clearDraft: () => draft.write(null),
    commit: (code: string, idAfterSave: string) => {
      saved = normalizeCode(code);
      const unsaved = text() === saved ? null : text();
      if (idAfterSave !== draftId) {
        draft.write(null);
        draft = createDraft(idAfterSave);
        draftId = idAfterSave;
      }

      draft.write(unsaved);
    },
    reconcileSavedCode: (code: string) => {
      const next = normalizeCode(code);
      if (next === saved) return;

      const current = text();
      const wasClean = current === saved;
      saved = next;
      if (wasClean) {
        replaceSavedCode(editor.view, next);
      } else {
        draft.write(current === saved ? null : current);
      }
    },
    destroy: () => {
      window.removeEventListener('pagehide', flushDraft);
      draft.flush();
      editor.view.destroy();
    },
  };
};

export type ScriptEditorSession = ReturnType<typeof mountEditor>;

export const useScriptEditor = (options: {
  parent: () => HTMLElement | undefined;
  id: () => string;
  initial: () => string;
  onEdit: () => void;
}) => {
  const { t, locale } = useI18n();
  const language = () => ({ label: t('script.editor'), locale: locale() });
  const [editor, setEditor] = createSignal<ScriptEditorSession | undefined>(
    undefined,
    { name: 'script editor' }
  );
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
      options.id()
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
    dirty: () =>
      code() !== undefined && code() !== normalizeCode(options.initial()),
  };
};
