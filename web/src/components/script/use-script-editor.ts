import { createEffect, createSignal, onSettled } from 'solid-js';
import { saveProcessor } from '../../api/script';
import { useI18n } from '../../i18n';
import {
  createLuaEditor,
  highlightScriptError,
  type LuaEditorOptions,
} from './code-mirror';
import { createDraft } from './draft';

type SaveResult =
  | { status: 'idle' | 'saving' }
  | { status: 'error'; error: unknown };

const normalizeCode = (code: string) => code.replace(/\r\n?/g, '\n');

type MountOptions = {
  parent: HTMLElement;
  feedId: string;
  initial: string;
  language: LuaEditorOptions['language'];
  onEdit: (dirty: boolean) => void;
  onSave: () => void;
};

const mountEditor = (options: MountOptions) => {
  let saved = normalizeCode(options.initial);
  const draft = createDraft(options.feedId);
  const code = normalizeCode(draft.read() ?? saved);
  const editor = createLuaEditor({
    parent: options.parent,
    code,
    language: options.language,
    onSave: options.onSave,
    onChange: (text) => {
      options.onEdit(text !== saved);
      draft.schedule(text === saved ? null : text);
    },
  });

  window.addEventListener('pagehide', draft.flush);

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
      window.removeEventListener('pagehide', draft.flush);
      draft.flush();
      editor.view.destroy();
    },
  };
};

type EditorSession = ReturnType<typeof mountEditor>;

type ScriptEditorOptions = {
  feedId: () => string;
  initial: () => string;
  parent: () => HTMLElement | undefined;
  onSave: () => void;
};

export const useScriptEditor = (options: ScriptEditorOptions) => {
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
    const parent = options.parent();
    if (!parent) return;

    const session = mountEditor({
      parent,
      feedId: options.feedId(),
      initial: options.initial(),
      language: language(),
      onSave: options.onSave,
      onEdit: (changed) => {
        setDirty(changed);
        if (result().status !== 'saving') setResult({ status: 'idle' });
      },
    });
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
  allowEmpty: boolean
): Promise<'saved' | 'confirm-clear' | undefined> => {
  const editor = state.editor();
  if (!editor || state.result().status === 'saving') return undefined;

  const code = editor.text();
  if (code === '' && !allowEmpty) return 'confirm-clear';

  state.setResult({ status: 'saving' });
  try {
    const saved = await saveProcessor(feedId, code, state.signal);
    if (state.signal.aborted) return undefined;

    state.setDirty(editor.commit(saved.code));
    state.setResult({ status: 'idle' });

    return 'saved';
  } catch (error) {
    if (state.signal.aborted) return undefined;

    state.setResult({ status: 'error', error });
    if (editor.text() === code) highlightScriptError(editor.view, error);
  }
};
