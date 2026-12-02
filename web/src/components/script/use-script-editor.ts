import { createEffect, createSignal, onSettled } from 'solid-js';
import { useI18n } from '../../i18n';
import { createLuaEditor } from './code-mirror';
import { createDraft } from './draft';

type EditorOptions = Parameters<typeof createLuaEditor>[0];

const normalizeCode = (code: string) => code.replace(/\r\n?/g, '\n');

const mountEditor = (options: EditorOptions, id: string) => {
  let saved = normalizeCode(options.code);
  const draft = createDraft(id);
  const pending = normalizeCode(draft.read() ?? saved);
  const editor = createLuaEditor({
    ...options,
    code: pending,
    onChange: (code) => {
      draft.schedule(code === saved ? null : code);
      options.onChange(code);
    },
  });
  const text = () => editor.view.state.doc.toString();
  window.addEventListener('pagehide', draft.flush);

  return {
    ...editor,
    text,
    clearDraft: () => draft.write(null),
    commit: (code: string, idAfterSave: string) => {
      saved = normalizeCode(code);
      const unsaved = text() === saved ? null : text();
      draft.write(idAfterSave === id ? unsaved : null);
      if (idAfterSave !== id && unsaved !== null) {
        createDraft(idAfterSave).write(unsaved);
      }
    },
    destroy: () => {
      window.removeEventListener('pagehide', draft.flush);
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
  onSave: () => void;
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
        onSave: options.onSave,
        onChange: setCode,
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
