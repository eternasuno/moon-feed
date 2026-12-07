import { useNavigate } from '@solidjs/router';
import { createSignal, onCleanup } from 'solid-js';
import { create, update } from '../../api/scripts';
import type { ScriptDetail, ScriptInput } from '../../api/types';
import { useI18n } from '../../i18n';
import { useToast } from '../toast';
import type { ScriptEditorSession } from './use-script-editor';

export const useScriptSave = (
  setSaved: (script: ScriptDetail) => void,
  reportError: (code: string, error: unknown) => void
) => {
  const { t } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const [saving, setSaving] = createSignal(false, { name: 'saving script' });
  const controller = new AbortController();
  const { signal } = controller;
  onCleanup(() => controller.abort());
  const save = async (
    id: string | undefined,
    input: ScriptInput,
    session: ScriptEditorSession
  ) => {
    setSaving(true);
    reportError(input.code, null);
    try {
      const script = await (id
        ? update(id, input, signal)
        : create(input, signal));
      signal.throwIfAborted();

      session.commit(script.code, script.id);
      setSaved(script);
      toast.show(t('script.saved'));
      if (!id) {
        navigate(`/scripts/${encodeURIComponent(script.id)}`, {
          replace: true,
        });
      }
    } catch (failure) {
      setSaving(false);
      if (!signal.aborted) reportError(input.code, failure);
    } finally {
      setSaving(false);
    }
  };

  return { saving, save };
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
    if (pending()) return;

    setPending(true);
    setError(null);
    const status = script.status === 'active' ? 'paused' : 'active';
    try {
      const updated = await update(script.id, { status }, signal);
      signal.throwIfAborted();
      setSaved(updated);
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      setPending(false);
    }
  };

  return { pending, error, toggleStatus };
};
