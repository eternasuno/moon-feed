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

export const ScriptDocs = () => {
  const { t } = useI18n();
  const [open, setOpen] = createSignal(false, { name: 'script docs open' });

  return (
    <>
      <button
        type="button"
        class="btn btn-sm btn-ghost"
        aria-haspopup="dialog"
        onClick={() => setOpen(true)}
      >
        <Icon name="book" />
        {t('script.docs')}
      </button>
      <Show when={open()}>
        <DocsDialog onClose={() => setOpen(false)} />
      </Show>
    </>
  );
};

const DocsDialog = (props: { onClose: () => void }) => {
  const { t } = useI18n();
  const titleId = createUniqueId();
  let dialog: HTMLDialogElement | undefined;
  onSettled(() => {
    dialog?.showModal();

    return () => dialog?.close();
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
      <div class="modal-box grid max-h-[90vh] w-11/12 max-w-4xl grid-rows-[auto_minmax(0,1fr)] gap-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 id={titleId} class="text-lg font-semibold">
            {t('script.docs')}
          </h2>
          <button
            type="button"
            class="btn btn-sm btn-ghost"
            autofocus
            onClick={() => props.onClose()}
          >
            {t('script.closeDocs')}
          </button>
        </div>
        <AsyncBoundary>
          <LoadedDocs />
        </AsyncBoundary>
      </div>
      <button
        type="button"
        class="modal-backdrop"
        tabindex={-1}
        aria-label={t('script.closeDocs')}
        onClick={() => props.onClose()}
      />
    </dialog>
  );
};

const LoadedDocs = () => {
  const { t } = useI18n();
  const markdown = createMemo(() => withAbort(getScriptDocs), {
    name: 'script documentation Markdown',
  });
  const html = createMemo(() => marked.parse(markdown(), { async: false }), {
    name: 'script documentation HTML',
  });

  return (
    <div class="grid min-h-0 grid-rows-[auto_minmax(0,1fr)] gap-3">
      <CopyButton
        text={markdown()}
        label={t('script.copyDocs')}
        class="btn btn-sm justify-self-start"
        showLabel
      />
      {/* /api/script-docs serves Moonfeed's embedded documentation. */}
      <div
        class="prose prose-sm max-w-none overflow-auto wrap-anywhere"
        innerHTML={html()}
      />
    </div>
  );
};
