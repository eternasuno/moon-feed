import { useNavigate } from '@solidjs/router';
import { createSignal } from 'solid-js';
import { create, get } from '../api/scripts';
import type { ScriptDetail, ScriptInput } from '../api/types';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { usePageSignal } from '../resources';

export type ScriptCreation = ReturnType<typeof useScriptCreation>;

const pausedScript = (name: string, source?: ScriptDetail): ScriptInput => ({
  name,
  status: 'paused',
  code: source?.code ?? '',
  feed_ids: source?.feed_ids ?? [],
  auth_required: source?.auth_required ?? false,
  interval_min: source?.interval_min ?? null,
  timeout_sec: source?.timeout_sec ?? null,
  memory_mib: source?.memory_mib ?? null,
  cache_mib: source?.cache_mib ?? null,
});

export const useScriptCreation = () => {
  const signal = usePageSignal();
  const navigate = useNavigate();
  const { t, translateError } = useI18n();
  const toast = useToast();
  const [pending, setPending] = createSignal<string | null>(null, {
    name: 'pending script creation',
  });
  const prepare = async (sourceId?: string) => {
    if (!sourceId) return pausedScript(t('scripts.untitled'));

    const source = await get(sourceId, signal);
    return pausedScript(t('scripts.copyName', { name: source.name }), source);
  };
  const submit = async (sourceId?: string) => {
    if (signal.aborted || pending() !== null) return;

    setPending(sourceId ?? 'new');
    try {
      const input = await prepare(sourceId);
      signal.throwIfAborted();

      const { id } = await create(input, signal);
      signal.throwIfAborted();

      navigate(`/scripts/${encodeURIComponent(id)}`, {
        state: { focusName: true },
      });
    } catch (failure) {
      if (signal.aborted) return;

      toast.show(() => translateError(failure), 'error');
      setPending(null);
    }
  };

  return { pending, createNew: () => submit(), duplicate: submit };
};
