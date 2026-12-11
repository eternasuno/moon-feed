import { useI18n } from '../i18n';
import { SaveButtonContent } from './save-button-content';

export const FormActions = (props: {
  idleLabel: string;
  pendingLabel: string;
  pending: boolean;
  onCancel: () => void;
}) => {
  const { t } = useI18n();

  return (
    <div class="modal-action mt-2 flex-wrap">
      <button
        type="button"
        class="btn btn-ghost"
        disabled={props.pending}
        onClick={props.onCancel}
      >
        {t('confirm.cancel')}
      </button>
      <button type="submit" class="btn btn-primary" disabled={props.pending}>
        <SaveButtonContent
          idleLabel={props.idleLabel}
          pendingLabel={props.pendingLabel}
          pending={props.pending}
          pendingClass="justify-center"
        />
      </button>
    </div>
  );
};
