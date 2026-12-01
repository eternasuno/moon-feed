import { useNavigate } from '@solidjs/router';
import { createSignal, createUniqueId, onCleanup, Show } from 'solid-js';
import { deleteFeed } from '../../feeds-api';
import { useI18n } from '../../i18n';
import type { Feed } from '../../types';

type DeleteResult =
  | { status: 'idle' | 'deleting' }
  | { status: 'error'; error: unknown };

export const DeleteFeed = (props: { feed: Feed }) => {
  const { t } = useI18n();
  const navigate = useNavigate();
  const titleId = createUniqueId();
  const promptId = `${titleId}-prompt`;
  const [result, setResult] = createSignal<DeleteResult>({ status: 'idle' });
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  let dialog: HTMLDialogElement | undefined;
  const remove = async () => {
    if (result().status === 'deleting') return;

    setResult({ status: 'deleting' });
    try {
      await deleteFeed(props.feed.id, controller.signal);
      if (controller.signal.aborted) return;

      dialog?.close();
      navigate('/', { replace: true });
    } catch (error) {
      if (!controller.signal.aborted) setResult({ status: 'error', error });
    }
  };

  return (
    <div class="border-t border-base-300 pt-5">
      <button
        type="button"
        class="btn btn-outline btn-error"
        onClick={() => {
          setResult({ status: 'idle' });
          dialog?.showModal();
        }}
      >
        {t('feeds.delete')}
      </button>
      <dialog
        class="modal"
        aria-labelledby={titleId}
        aria-describedby={promptId}
        ref={dialog}
        onCancel={(event) => {
          if (result().status === 'deleting') event.preventDefault();
        }}
      >
        <DeletePrompt
          name={props.feed.name}
          titleId={titleId}
          promptId={promptId}
          result={result()}
          onDelete={() => void remove()}
          onCancel={() => dialog?.close()}
        />
      </dialog>
    </div>
  );
};

const DeletePrompt = (props: {
  name: string;
  titleId: string;
  promptId: string;
  result: DeleteResult;
  onDelete: () => void;
  onCancel: () => void;
}) => {
  const { t, translateError } = useI18n();
  const deleting = () => props.result.status === 'deleting';
  const failure = () =>
    props.result.status === 'error' ? props.result : undefined;

  return (
    <div class="modal-box">
      <h2 id={props.titleId} class="text-lg font-semibold">
        {t('feeds.delete')}
      </h2>
      <p id={props.promptId} class="mt-2 wrap-anywhere">
        {t('feeds.deletePrompt', { name: props.name })}
      </p>
      <Show when={failure()}>
        {(result) => (
          <p role="alert" class="alert alert-error mt-4">
            {translateError(result().error)}
          </p>
        )}
      </Show>
      <div class="modal-action">
        <button
          class="btn"
          type="button"
          disabled={deleting()}
          onClick={props.onCancel}
        >
          {t('feeds.cancel')}
        </button>
        <button
          class="btn btn-error"
          type="button"
          disabled={deleting()}
          onClick={props.onDelete}
        >
          {t(deleting() ? 'feeds.deleting' : 'feeds.delete')}
        </button>
      </div>
    </div>
  );
};
