import type { JSX } from '@solidjs/web';
import { createSignal, Show } from 'solid-js';
import { create, update } from '../api/feeds';
import type { Feed, FeedInput } from '../api/types';
import { ModalDialog } from '../components/confirm-dialog';
import { ErrorAlert } from '../components/feedback';
import {
  fieldError,
  formError,
  readOptionalNumber,
  TextField,
} from '../components/form-fields';
import { InheritableNumberField } from '../components/inheritable-number-field';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { usePageSignal } from '../resources';

type EditorProps = {
  feed?: Feed;
  defaultMaxItems: number;
  onClose: () => void;
  onSaved: () => void;
};

const readInput = (data: FormData): FeedInput => {
  const name = String(data.get('name')).trim();

  return {
    url: String(data.get('url')).trim(),
    name: name || undefined,
    max_items: readOptionalNumber(data, 'max_items'),
  };
};

const useSaveFeed = (props: EditorProps) => {
  const { t } = useI18n();
  const { show } = useToast();
  const signal = usePageSignal();
  const [pending, setPending] = createSignal(false, { name: 'saving feed' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'save feed error',
  });
  const save = async (input: FeedInput) => {
    setPending(true);
    setError(null);
    try {
      const feed = props.feed;
      if (feed) await update(feed.id, input, signal);
      else await create(input, signal);
      if (signal.aborted) return;

      show(() => t('feeds.saved'));
      props.onSaved();
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      if (!signal.aborted) setPending(false);
    }
  };
  const submit: JSX.EventHandler<HTMLFormElement, SubmitEvent> = (event) => {
    event.preventDefault();
    if (pending()) return;

    void save(readInput(new FormData(event.currentTarget)));
  };

  return { pending, error, submit, clearError: () => setError(null) };
};

export const FeedEditor = (props: EditorProps) => {
  const { t } = useI18n();
  const save = useSaveFeed(props);
  let form: HTMLFormElement | undefined;

  return (
    <ModalDialog
      open
      title={t(props.feed ? 'feeds.edit' : 'feeds.add')}
      pending={save.pending()}
      onClose={props.onClose}
    >
      <form
        ref={form}
        class="grid min-w-0 gap-4"
        onSubmit={save.submit}
        onInput={save.clearError}
      >
        <FeedFields
          feed={props.feed}
          defaultMaxItems={props.defaultMaxItems}
          pending={save.pending()}
          error={save.error()}
        />
        <Show when={formError(save.error(), form)}>
          {(error) => <ErrorAlert error={error()} />}
        </Show>
        <EditorActions pending={save.pending()} onClose={props.onClose} />
      </form>
    </ModalDialog>
  );
};

const FeedFields = (props: {
  feed?: Feed;
  defaultMaxItems: number;
  pending: boolean;
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <fieldset disabled={props.pending} class="grid min-w-0 gap-4">
      <TextField
        name="url"
        type="url"
        label={t('feeds.url')}
        hint={t('feeds.url.hint')}
        value={props.feed?.url ?? ''}
        required
        error={fieldError(props.error, 'url')}
      />
      <TextField
        name="name"
        label={t('feeds.name')}
        placeholder={t('feeds.name.placeholder')}
        value={props.feed?.name ?? ''}
        error={fieldError(props.error, 'name')}
      />
      <div class="divider my-0" />
      <InheritableNumberField
        name="max_items"
        size="sm"
        label={t('feeds.maxItems')}
        description={t('feeds.maxItems.hint')}
        unit={t('settings.unit.items')}
        min={1}
        max={500}
        value={props.feed?.max_items ?? null}
        global={props.defaultMaxItems}
        error={fieldError(props.error, 'max_items')}
      />
    </fieldset>
  );
};

const EditorActions = (props: { pending: boolean; onClose: () => void }) => {
  const { t } = useI18n();

  return (
    <div class="modal-action mt-2 flex-wrap">
      <button
        type="button"
        class="btn btn-ghost"
        disabled={props.pending}
        onClick={props.onClose}
      >
        {t('confirm.cancel')}
      </button>
      <button type="submit" class="btn btn-primary" disabled={props.pending}>
        <span class="grid items-center">
          <span
            class={['col-start-1 row-start-1', { invisible: props.pending }]}
          >
            {t('feeds.save')}
          </span>
          <span
            class={[
              'col-start-1 row-start-1 flex items-center justify-center gap-2',
              { invisible: !props.pending },
            ]}
          >
            <span
              aria-hidden="true"
              class="loading loading-spinner loading-xs"
            />
            {t('feeds.saving')}
          </span>
        </span>
      </button>
    </div>
  );
};
