import { createEffect, createSignal, onSettled } from 'solid-js';
import { useI18n } from '../../i18n';
import { createLuaEditor } from './code-mirror';
import { createDraft } from './draft';

type EditorOptions = Parameters<typeof createLuaEditor>[0];

const normalizeCode = (code: string) => code.replace(/\r\n?/g, '\n');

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
  options: Omit<EditorOptions, 'onChange'>,
  id: string,
  onEdit: () => void
) => {
  let saved = normalizeCode(options.code);
  const draft = createDraft(id);
  const stored = draft.read();
  const pending = normalizeCode(stored ?? saved);
  if (stored !== null && pending === saved) draft.write(null);

  const editor = createLuaEditor({
    ...options,
    code: pending,
    onChange: (code) => {
      draft.schedule(code === saved ? null : code);
      onEdit();
    },
  });
  if (pending !== saved) onEdit();
  const text = () => editor.view.state.doc.toString();
  const destroy = attachDraftCleanup(editor.view, () => draft.flush());

  return {
    ...editor,
    text,
    clearDraft: () => draft.write(null),
    commit: (code: string) => {
      saved = normalizeCode(code);
      const current = text();
      draft.write(current === saved ? null : current);
    },
    destroy,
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

  onSettled(() => {
    const parent = options.parent();
    if (!parent) return;

    const session = mountEditor(
      { parent, code: options.initial(), language: language() },
      options.id(),
      options.onEdit
    );
    setEditor(session);

    return session.destroy;
  });
  createEffect(
    () => ({ editor: editor(), language: language() }),
    (state) => state.editor?.localize(state.language),
    { name: 'script editor language' }
  );

  return { editor };
};
