import { useNavigate } from '@solidjs/router';
import { createSignal, onCleanup } from 'solid-js';
import { create, update } from '../../api/scripts';
import type { ScriptDetail, ScriptInput } from '../../api/types';
import { useI18n } from '../../i18n';
import { useToast } from '../toast';
import { highlightScriptError } from './code-mirror';
import type { ScriptEditorSession } from './use-script-editor';

const highlightSaveError = (
  session: ScriptEditorSession,
  code: string,
  error: unknown
) => {
  if (session.text() === code && error instanceof Error) {
    highlightScriptError(session.view, error.message);
  }
};

export const useScriptSave = (setSaved: (script: ScriptDetail) => void) => {
  const { t } = useI18n();
  const navigate = useNavigate();
  const toast = useToast();
  const [saving, setSaving] = createSignal(false, { name: 'saving script' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'save script error',
  });
  const controller = new AbortController();
  const { signal } = controller;
  onCleanup(() => controller.abort());
  const publish = (script: ScriptDetail, previousId: string | undefined) => {
    setSaved(script);
    toast.show(t('script.saved'));
    if (!previousId) {
      navigate(`/scripts/${encodeURIComponent(script.id)}`, { replace: true });
    }
  };
  const save = async (
    id: string | undefined,
    input: ScriptInput,
    session: ScriptEditorSession
  ) => {
    setSaving(true);
    setError(null);
    highlightScriptError(session.view, '');
    try {
      const script = id
        ? await update(id, input, signal)
        : await create(input, signal);
      if (signal.aborted) return;

      session.commit(script.code, script.id);
      publish(script, id);
    } catch (failure) {
      if (signal.aborted) return;

      setError(failure);
      highlightSaveError(session, input.code, failure);
    } finally {
      setSaving(false);
    }
  };

  return { saving, error, save };
};

export const useScriptStatus = (setSaved: (script: ScriptDetail) => void) => {
  const [pending, setPending] = createSignal(false, {
    name: 'updating script status',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'script status error',
  });
  const controller = new AbortController();
  const { signal } = controller;
  onCleanup(() => controller.abort());
  const toggleStatus = async (script: ScriptDetail) => {
    const status = script.status === 'active' ? 'paused' : 'active';
    setPending(true);
    setError(null);
    try {
      const updated = await update(script.id, { status }, signal);
      if (!signal.aborted) setSaved(updated);
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      setPending(false);
    }
  };

  return { pending, error, toggleStatus };
};
