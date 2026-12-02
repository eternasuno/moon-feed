import { useNavigate } from '@solidjs/router';
import { createSignal, onCleanup, Show } from 'solid-js';
import { remove } from '../../api/scripts';
import type { ScriptDetail } from '../../api/types';
import { useI18n } from '../../i18n';
import { ConfirmDialog } from '../confirm-dialog';
import { useToast } from '../toast';

export const DeleteScript = (props: {
  script: ScriptDetail;
  onDeleted: () => void;
}) => {
  const { t } = useI18n();
  const [open, setOpen] = createSignal(false, { name: 'script delete dialog' });

  return (
    <>
      <button
        type="button"
        class="btn btn-error btn-outline justify-self-start"
        onClick={() => setOpen(true)}
      >
        {t('script.delete')}
      </button>
      <Show when={open()}>
        <DeleteScriptDialog
          script={props.script}
          onDeleted={props.onDeleted}
          onClose={() => setOpen(false)}
        />
      </Show>
    </>
  );
};

type DialogProps = {
  script: ScriptDetail;
  onDeleted: () => void;
  onClose: () => void;
};

const useDeleteScript = (props: DialogProps) => {
  const { t } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const [pending, setPending] = createSignal(false, {
    name: 'deleting script',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'delete script error',
  });
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const confirm = async () => {
    if (pending()) return;

    const { signal } = controller;
    setPending(true);
    setError(null);
    try {
      await remove(props.script.id, signal);
      if (signal.aborted) return;

      props.onDeleted();
      toast.show(t('script.deleted'));
      navigate('/', { replace: true });
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      setPending(false);
    }
  };

  return { pending, error, confirm };
};

const DeleteScriptDialog = (props: DialogProps) => {
  const { t } = useI18n();
  const deletion = useDeleteScript(props);

  return (
    <ConfirmDialog
      open
      title={t('script.deleteTitle', { name: props.script.name })}
      message={t('script.deleteNote')}
      confirmLabel={t('script.delete')}
      pending={deletion.pending()}
      error={deletion.error()}
      onConfirm={() => void deletion.confirm()}
      onClose={props.onClose}
    />
  );
};
