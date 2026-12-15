import { createSignal } from 'solid-js';
import { update } from '../../api/scripts';
import type { ScriptDetail, ScriptInput } from '../../api/types';
import { useI18n } from '../../i18n';
import { usePageSignal } from '../../resources';
import { useToast } from '../toast';
import type { ScriptEditorSession } from './use-script-editor';

export const useScriptSave = (
  setSaved: (script: ScriptDetail) => void,
  reportError: (code: string, error: unknown) => void
) => {
  const { t } = useI18n();
  const toast = useToast();
  const [saving, setSaving] = createSignal(false, { name: 'saving script' });
  const signal = usePageSignal();
  const save = async (
    id: string,
    input: ScriptInput,
    session: ScriptEditorSession
  ) => {
    setSaving(true);
    reportError(input.code, null);
    try {
      const script = await update(id, input, signal);
      signal.throwIfAborted();

      session.commit(script.code);
      setSaved(script);
      toast.show(t('script.saved'));
    } catch (failure) {
      setSaving(false);
      if (!signal.aborted) reportError(input.code, failure);
    } finally {
      setSaving(false);
    }
  };

  return { saving, save };
};
