import { createSignal } from 'solid-js';
import { runNow } from '../api/scripts';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';

export type RunActions = ReturnType<typeof useRunActions>;

export const useRunActions = (signal: AbortSignal, refresh: () => void) => {
  const { t, translateError } = useI18n();
  const toast = useToast();
  const [pending, setPending] = createSignal(new Set<string>(), {
    name: 'pending run requests',
  });
  const run = async (id: string) => {
    if (signal.aborted || pending().has(id)) return;

    setPending((ids) => new Set(ids).add(id));
    try {
      await runNow(id, signal);
      if (signal.aborted) return;

      toast.show(() => t('scripts.runQueued'));
    } catch (failure) {
      if (signal.aborted) return;

      toast.show(() => translateError(failure), 'error');
    }

    setPending((ids) => {
      const remaining = new Set(ids);
      remaining.delete(id);

      return remaining;
    });
    refresh();
  };

  return { pending, run };
};
