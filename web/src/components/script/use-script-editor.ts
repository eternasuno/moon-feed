import { createEffect, createSignal, onSettled } from 'solid-js';
import { useI18n } from '../../i18n';
import { saveProcessor } from '../../script-api';
import { createLuaEditor, highlightScriptError } from './code-mirror';
import { createDraft } from './draft';

export type SaveResult =
  | { status: 'idle' | 'saving' | 'saved' }
  | { status: 'error'; error: unknown };

const normalizeCode = (code: string) => code.replace(/\r\n?/g, '\n');

const mountEditor = (
  parent: HTMLElement,
  feedId: string,
  initial: string,
  language: Parameters<typeof createLuaEditor>[2],
  onEdit: (dirty: boolean) => void
) => {
  let saved = normalizeCode(initial);
  const draft = createDraft(feedId);
  const code = normalizeCode(draft.read() ?? saved);
  const editor = createLuaEditor(parent, code, language, (text) => {
    onEdit(text !== saved);
    draft.schedule(text === saved ? null : text);
  });

  return {
    ...editor,
    dirty: code !== saved,
    text: () => editor.view.state.doc.toString(),
    discard: () => {
      editor.reset(saved);
      draft.write(null);
    },
    commit: (code: string) => {
      saved = normalizeCode(code);
      const current = editor.view.state.doc.toString();
      draft.write(current === saved ? null : current);

      return current !== saved;
    },
    destroy: () => {
      draft.flush();
      editor.view.destroy();
    },
  };
};

type EditorSession = ReturnType<typeof mountEditor>;

export const useScriptEditor = (
  feedId: () => string,
  initial: () => string,
  parent: () => HTMLElement | undefined
) => {
  const { t, locale } = useI18n();
  const language = () => ({ label: t('script.editor'), locale: locale() });
  const [editor, setEditor] = createSignal<EditorSession | undefined>(
    undefined,
    { name: 'Lua editor' }
  );
  const [dirty, setDirty] = createSignal(false, {
    name: 'unsaved script draft',
  });
  const [result, setResult] = createSignal<SaveResult>(
    { status: 'idle' },
    { name: 'script save result' }
  );
  const controller = new AbortController();
  onSettled(() => {
    const element = parent();
    if (!element) return;

    const session = mountEditor(
      element,
      feedId(),
      initial(),
      language(),
      (changed) => {
        setDirty(changed);
        if (result().status !== 'saving') setResult({ status: 'idle' });
      }
    );
    setEditor(session);
    setDirty(session.dirty);

    return () => {
      controller.abort();
      session.destroy();
    };
  });
  createEffect(
    () => ({ editor: editor(), language: language() }),
    ({ editor, language }) => {
      editor?.localize(language);
    },
    { name: 'Lua editor language' }
  );

  return {
    editor,
    dirty,
    setDirty,
    result,
    setResult,
    signal: controller.signal,
  };
};

export type ScriptEditorState = ReturnType<typeof useScriptEditor>;

export const saveScript = async (
  state: ScriptEditorState,
  feedId: string,
  confirmClear: () => boolean
) => {
  const editor = state.editor();
  if (!editor || state.result().status === 'saving') return;

  const code = editor.text();
  if (code === '' && !confirmClear()) return;

  state.setResult({ status: 'saving' });
  try {
    const saved = await saveProcessor(feedId, code, state.signal);
    if (state.signal.aborted) return;

    state.setDirty(editor.commit(saved.code));
    state.setResult({ status: 'saved' });
  } catch (error) {
    if (state.signal.aborted) return;

    state.setResult({ status: 'error', error });
    if (editor.text() === code) highlightScriptError(editor.view, error);
  }
};
