import { marked } from 'marked';
import {
  createMemo,
  createSignal,
  createUniqueId,
  onSettled,
  Show,
} from 'solid-js';
import { withAbort } from '../resources';
import { backdropDismiss } from './backdrop-dismiss';
import { AsyncBoundary, CopyButton } from './feedback';
import { Icon } from './icons';

type DocsProps = {
  label: string;
  closeLabel: string;
  copyLabel: string;
  load: (signal?: AbortSignal) => Promise<string>;
};

export const DocsButton = (props: DocsProps & { disabled?: boolean }) => {
  const [open, setOpen] = createSignal(false, { name: 'docs open' });
  let trigger: HTMLButtonElement | undefined;
  const close = () => setOpen(false);

  return (
    <>
      <button
        ref={trigger}
        class="btn btn-ghost btn-sm"
        type="button"
        aria-haspopup="dialog"
        disabled={props.disabled}
        onClick={() => setOpen(true)}
      >
        <Icon name="book" />
        {props.label}
      </button>
      <Show when={open()}>
        <DocsDialog
          label={props.label}
          closeLabel={props.closeLabel}
          copyLabel={props.copyLabel}
          load={props.load}
          onClose={close}
          restoreFocus={() => trigger?.focus()}
        />
      </Show>
    </>
  );
};

const DocsDialog = (
  props: DocsProps & {
    onClose: () => void;
    restoreFocus: () => void;
  }
) => {
  const titleId = createUniqueId();
  const backdrop = backdropDismiss(() => props.onClose());
  let dialog: HTMLDialogElement | undefined;
  onSettled(() => {
    dialog?.showModal();

    return () => {
      dialog?.close();
      props.restoreFocus();
    };
  });

  return (
    <dialog
      ref={dialog}
      {...backdrop}
      class="modal"
      aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault();
        props.onClose();
      }}
    >
      <div class="modal-box flex max-h-[85dvh] max-w-3xl flex-col gap-4">
        <header class="flex flex-wrap items-center justify-between gap-3">
          <h2 id={titleId} class="text-lg font-semibold">
            {props.label}
          </h2>
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            autofocus
            onClick={() => props.onClose()}
          >
            {props.closeLabel}
          </button>
        </header>
        <AsyncBoundary>
          <DocsContent load={props.load} copyLabel={props.copyLabel} />
        </AsyncBoundary>
      </div>
    </dialog>
  );
};

const DocsContent = (props: Pick<DocsProps, 'load' | 'copyLabel'>) => {
  const markdown = createMemo(() => withAbort(props.load), {
    name: 'documentation Markdown',
  });
  const html = createMemo(() => marked.parse(markdown(), { async: false }), {
    name: 'documentation HTML',
  });

  return (
    <>
      <div class="min-h-0 overflow-auto rounded-box border border-base-300 p-4">
        {/* Both documentation endpoints serve bundled Markdown. */}
        <div
          class="prose prose-sm max-w-none wrap-anywhere"
          innerHTML={html()}
        />
      </div>
      <div class="flex justify-end">
        <CopyButton
          text={markdown()}
          label={props.copyLabel}
          class="btn btn-soft btn-sm"
          showLabel
        />
      </div>
    </>
  );
};
