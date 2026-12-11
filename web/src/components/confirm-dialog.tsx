import { createEffect, createUniqueId, type ParentProps, Show } from 'solid-js';
import { useI18n } from '../i18n';
import { ErrorAlert } from './feedback';

type ModalProps = ParentProps<{
  open: boolean;
  title: string;
  description?: string;
  pending?: boolean;
  onClose: () => void;
}>;

export const ModalDialog = (props: ModalProps) => {
  const id = createUniqueId();
  let dialog: HTMLDialogElement | undefined;
  createEffect(
    () => props.open,
    (open) => {
      const element = dialog;
      if (!open || !element) return;

      element.showModal();

      return () => element.close();
    },
    { name: 'modal visibility' }
  );

  return (
    <dialog
      ref={dialog}
      class="modal modal-bottom sm:modal-middle"
      aria-labelledby={id}
      aria-describedby={props.description ? `${id}-description` : undefined}
      aria-busy={props.pending ? 'true' : undefined}
      onCancel={(event) => {
        event.preventDefault();
        if (!props.pending) props.onClose();
      }}
    >
      <div class="modal-box grid min-w-0 max-w-lg gap-4 p-5 sm:p-6">
        <h2 id={id} class="wrap-anywhere text-lg font-semibold">
          {props.title}
        </h2>
        <Show when={props.description}>
          <p
            id={`${id}-description`}
            class="wrap-anywhere text-base-content/80"
          >
            {props.description}
          </p>
        </Show>
        {props.children}
      </div>
    </dialog>
  );
};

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

export const ConfirmDialog = (props: ParentProps<ConfirmDialogProps>) => (
  <ModalDialog
    open={props.open}
    title={props.title}
    description={props.message}
    pending={props.pending}
    onClose={props.onClose}
  >
    {props.children}
    <Show when={props.error}>{(error) => <ErrorAlert error={error()} />}</Show>
    <ConfirmActions
      confirmLabel={props.confirmLabel}
      pending={props.pending}
      onConfirm={props.onConfirm}
      onClose={props.onClose}
    />
  </ModalDialog>
);

const ConfirmActions = (
  props: Pick<
    ConfirmDialogProps,
    'confirmLabel' | 'pending' | 'onConfirm' | 'onClose'
  >
) => {
  const { t } = useI18n();

  return (
    <div class="modal-action mt-2 flex-wrap border-t border-base-300 pt-4">
      <button
        type="button"
        class="btn border-base-300 bg-base-100 hover:bg-base-200"
        disabled={props.pending}
        autofocus
        onClick={props.onClose}
      >
        {t('confirm.cancel')}
      </button>
      <button
        type="button"
        class="btn btn-error"
        disabled={props.pending}
        onClick={props.onConfirm}
      >
        <span class="grid place-items-center">
          <span
            class={['col-start-1 row-start-1', { 'opacity-0': props.pending }]}
          >
            {props.confirmLabel}
          </span>
          <span
            aria-hidden="true"
            class={[
              'loading loading-spinner loading-xs col-start-1 row-start-1',
              { invisible: !props.pending },
            ]}
          />
        </span>
      </button>
    </div>
  );
};
