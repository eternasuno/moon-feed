import { marked } from 'marked';
import {
  createMemo,
  createSignal,
  createUniqueId,
  onSettled,
  Show,
} from 'solid-js';
import { getScriptDocs } from '../../api/scripts';
import { useI18n } from '../../i18n';
import { withAbort } from '../../resources';
import { AsyncBoundary, CopyButton } from '../feedback';
import { Icon } from '../icons';

export const ScriptDocs = (props: { disabled: boolean }) => {
  const { t } = useI18n();
  const [open, setOpen] = createSignal(false, { name: 'script docs open' });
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
        {t('script.docs')}
      </button>
      <Show when={open()}>
        <DocsDialog onClose={close} restoreFocus={() => trigger?.focus()} />
      </Show>
    </>
  );
};

const DocsDialog = (props: {
  onClose: () => void;
  restoreFocus: () => void;
}) => {
  const { t } = useI18n();
  const titleId = createUniqueId();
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
            {t('script.docs')}
          </h2>
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            autofocus
            onClick={() => props.onClose()}
          >
            {t('script.closeDocs')}
          </button>
        </header>
        <AsyncBoundary>
          <DocsContent />
        </AsyncBoundary>
      </div>
    </dialog>
  );
};

const DocsContent = () => {
  const { t } = useI18n();
  const markdown = createMemo(() => withAbort(getScriptDocs), {
    name: 'script documentation Markdown',
  });
  const html = createMemo(() => marked.parse(markdown(), { async: false }), {
    name: 'script documentation HTML',
  });

  return (
    <>
      <div class="min-h-0 overflow-auto rounded-box border border-base-300 p-4">
        {/* The script documentation endpoint serves bundled Markdown. */}
        <div
          class="prose prose-sm max-w-none wrap-anywhere"
          innerHTML={html()}
        />
      </div>
      <div class="flex justify-end">
        <CopyButton
          text={markdown()}
          label={t('script.copyDocs')}
          class="btn btn-soft btn-sm"
          showLabel
        />
      </div>
    </>
  );
};
