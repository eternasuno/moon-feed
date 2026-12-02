import { createEffect, createUniqueId, type ParentProps, Show } from 'solid-js';
import { useI18n } from '../i18n';
import { ErrorAlert } from './feedback';

type ConfirmDialogProps = {
  open: boolean;
  title: string;
  message: string;
  confirmLabel: string;
  pending?: boolean;
  error?: unknown;
  onConfirm: () => void;
  onClose: () => void;
};

export const ConfirmDialog = (props: ParentProps<ConfirmDialogProps>) => {
  const { t } = useI18n();
  const id = createUniqueId();
  let dialog: HTMLDialogElement | undefined;
  createEffect(
    () => props.open,
    (open) => {
      if (!dialog) return;
      const element = dialog;
      if (open) element.showModal();

      return () => element.close();
    },
    { name: 'confirm dialog visibility' }
  );

  return (
    <dialog
      ref={dialog}
      class="modal"
      aria-labelledby={`${id}-title`}
      aria-describedby={`${id}-message`}
      onCancel={(event) => {
        event.preventDefault();
        if (!props.pending) props.onClose();
      }}
    >
      <div class="modal-box grid gap-4">
        <h2 id={`${id}-title`} class="text-lg font-semibold">
          {props.title}
        </h2>
        <p id={`${id}-message`} class="wrap-anywhere text-base-content/80">
          {props.message}
        </p>
        {props.children}
        <Show when={props.error}>
          {(error) => <ErrorAlert error={error()} />}
        </Show>
        <div class="modal-action mt-2">
          <button
            type="button"
            class="btn btn-ghost"
            disabled={props.pending}
            autofocus
            onClick={() => props.onClose()}
          >
            {t('confirm.cancel')}
          </button>
          <button
            type="button"
            class="btn btn-error"
            disabled={props.pending}
            onClick={() => props.onConfirm()}
          >
            <Show when={props.pending}>
              <span class="loading loading-spinner loading-sm" />
            </Show>
            {props.confirmLabel}
          </button>
        </div>
      </div>
    </dialog>
  );
};
