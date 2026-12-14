import { createSignal } from 'solid-js';
import { deleteCacheEntries } from '../../api/scripts';
import { useI18n } from '../../i18n';
import { useConfirmedDelete } from '../catalog';
import { ConfirmDialog } from '../confirm-dialog';
import { useToast } from '../toast';

type SelectionProps = {
  scriptId: string;
  selected: Set<string>;
  refresh: () => void;
};

export const DeleteSelection = (props: SelectionProps) => {
  const { t } = useI18n();
  const [open, setOpen] = createSignal(false, { name: 'delete cache dialog' });
  const deletion = useDeleteSelection(props);
  const count = () => props.selected.size;

  return (
    <>
      <span role="status">{t('script.cacheSelected', { count: count() })}</span>
      <button
        type="button"
        class="btn btn-error btn-outline btn-sm ms-auto"
        aria-haspopup="dialog"
        onClick={() => {
          deletion.clearError();
          setOpen(true);
        }}
      >
        {t('script.cacheDelete')}
      </button>
      <ConfirmDialog
        open={open()}
        title={t(count() === 1 ? 'script.cacheTitleOne' : 'script.cacheTitle', {
          count: count(),
        })}
        message={t('script.cacheNote')}
        confirmLabel={t('script.cacheConfirm')}
        pending={deletion.pending()}
        error={deletion.error()}
        onClose={() => setOpen(false)}
        onConfirm={() => void deletion.confirm()}
      />
    </>
  );
};

const useDeleteSelection = (props: SelectionProps) => {
  const { t } = useI18n();
  const toast = useToast();
  let deleted = 0;

  return useConfirmedDelete(
    async (signal) => {
      const result = await deleteCacheEntries(
        props.scriptId,
        Array.from(props.selected),
        signal
      );
      deleted = result.deleted;
    },
    () => {
      toast.show(
        t(deleted === 1 ? 'script.cacheDeletedOne' : 'script.cacheDeleted', {
          count: deleted,
        })
      );
      props.refresh();
    }
  );
};
