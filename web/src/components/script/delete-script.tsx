import { useNavigate } from '@solidjs/router';
import { createSignal } from 'solid-js';
import { remove } from '../../api/scripts';
import type { ScriptDetail } from '../../api/types';
import { useI18n } from '../../i18n';
import { useConfirmedDelete } from '../catalog';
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
    <section class="grid min-w-0 gap-3 border-t border-base-300 pt-5">
      <h2 class="font-semibold">{t('script.danger')}</h2>
      <p class="text-sm text-base-content/70">{t('script.dangerHint')}</p>
      <button
        type="button"
        class="btn justify-self-start text-error hover:bg-error hover:text-error-content"
        aria-haspopup="dialog"
        disabled={props.disabled}
        onClick={(event) => {
          event.currentTarget.focus();
          deletion.clearError();
          setOpen(true);
        }}
      >
        {t('script.delete')}
      </button>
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
    </section>
  );
};

const useDeleteScript = (props: DeleteProps) => {
  const { t } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();

  return useConfirmedDelete(
    (signal) => remove(props.script.id, signal),
    () => {
      props.onDeleted();
      toast.show(t('script.deleted'));
      navigate('/', { replace: true });
    }
  );
};
