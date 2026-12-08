import { useNavigate } from '@solidjs/router';
import { createSignal, onCleanup } from 'solid-js';
import { remove } from '../../api/scripts';
import type { ScriptDetail } from '../../api/types';
import { useI18n } from '../../i18n';
import { Card } from '../card';
import { ConfirmDialog } from '../confirm-dialog';
import { useToast } from '../toast';

type DeleteProps = {
  script: ScriptDetail;
  disabled: boolean;
  onDeleted: () => void;
};

export const DeleteScript = (props: DeleteProps) => {
  const { t } = useI18n();
  const [open, setOpen] = createSignal(false, {
    name: 'delete script dialog open',
  });
  const deletion = useDeleteScript(props);

  return (
    <Card
      tone="danger"
      title={t('script.danger')}
      description={t('script.dangerHint')}
      actions={
        <button
          type="button"
          class="btn btn-error btn-outline"
          aria-haspopup="dialog"
          disabled={props.disabled}
          onClick={() => {
            deletion.clearError();
            setOpen(true);
          }}
        >
          {t('script.delete')}
        </button>
      }
    >
      <ConfirmDialog
        open={open()}
        title={t('script.deleteTitle', { name: props.script.name })}
        message={t('script.deleteNote')}
        confirmLabel={t('script.delete')}
        pending={deletion.pending()}
        error={deletion.error()}
        onClose={() => setOpen(false)}
        onConfirm={() => void deletion.confirm()}
      />
    </Card>
  );
};

const useDeleteScript = (props: DeleteProps) => {
  const { t } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const [pending, setPending] = createSignal(false, {
    name: 'deleting script',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'script deletion error',
  });
  const controller = new AbortController();
  const { signal } = controller;
  onCleanup(() => controller.abort());
  const confirm = async () => {
    if (pending()) return;

    setPending(true);
    setError(null);
    try {
      await remove(props.script.id, signal);
      signal.throwIfAborted();
      props.onDeleted();
      toast.show(t('script.deleted'));
      navigate('/', { replace: true });
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      setPending(false);
    }
  };

  return { pending, error, clearError: () => setError(null), confirm };
};
