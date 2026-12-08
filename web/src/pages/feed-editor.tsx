import type { JSX } from '@solidjs/web';
import { createSignal, createUniqueId, Show } from 'solid-js';
import { create, update } from '../api/feeds';
import type { Feed, FeedInput } from '../api/types';
import { ModalDialog } from '../components/confirm-dialog';
import { ErrorAlert } from '../components/feedback';
import { fieldError, formError, TextField } from '../components/form-fields';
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
  const maxItems = data.get('max_items');

  return {
    url: String(data.get('url')).trim(),
    name: name || undefined,
    max_items: maxItems === null ? null : Number(maxItems),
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
        <fieldset disabled={save.pending()} class="grid min-w-0 gap-4">
          <TextField
            name="url"
            type="url"
            label={t('feeds.url')}
            value={props.feed?.url ?? ''}
            required
            error={fieldError(save.error(), 'url')}
          />
          <TextField
            name="name"
            label={t('feeds.name')}
            value={props.feed?.name ?? ''}
            error={fieldError(save.error(), 'name')}
          />
          <ItemLimit
            value={props.feed?.max_items ?? null}
            global={props.defaultMaxItems}
            error={fieldError(save.error(), 'max_items')}
          />
        </fieldset>
        <Show when={formError(save.error(), form)}>
          {(error) => <ErrorAlert error={error()} />}
        </Show>
        <EditorActions pending={save.pending()} onClose={props.onClose} />
      </form>
    </ModalDialog>
  );
};

const ItemLimit = (props: {
  value: number | null;
  global: number;
  error?: unknown;
}) => {
  const { t, locale, translateError } = useI18n();
  const errorId = createUniqueId();
  const [followGlobal, setFollowGlobal] = createSignal(
    () => props.value === null,
    { name: 'feed follows global limit' }
  );

  return (
    <fieldset class="grid min-w-0 gap-2">
      <legend class="mb-2 text-sm font-medium">{t('feeds.maxItems')}</legend>
      <label class="flex w-fit cursor-pointer flex-wrap items-center gap-2 text-sm">
        <input
          type="checkbox"
          class="toggle toggle-primary toggle-sm"
          checked={followGlobal()}
          aria-describedby={followGlobal() && props.error ? errorId : undefined}
          onChange={(event) => setFollowGlobal(event.currentTarget.checked)}
        />
        {t('fields.useGlobal', {
          value: props.global.toLocaleString(locale()),
          unit: t('settings.unit.items'),
        })}
      </label>
      <ItemLimitInputs
        value={props.value}
        global={props.global}
        followsGlobal={followGlobal()}
        errorId={props.error ? errorId : undefined}
      />
      <Show when={props.error}>
        {(error) => (
          <p id={errorId} role="alert" class="wrap-anywhere text-sm text-error">
            {translateError(error())}
          </p>
        )}
      </Show>
    </fieldset>
  );
};

const ItemLimitInputs = (props: {
  value: number | null;
  global: number;
  followsGlobal: boolean;
  errorId?: string;
}) => {
  const { t } = useI18n();

  return (
    <>
      <label
        class={[
          'input w-40 max-w-full',
          { 'input-error': Boolean(props.errorId) },
        ]}
        hidden={!props.followsGlobal}
      >
        <input
          type="number"
          value={props.global}
          disabled
          aria-label={t('feeds.maxItems')}
          aria-invalid={props.errorId ? 'true' : undefined}
          aria-describedby={props.errorId}
        />
        <span class="text-sm text-base-content/60">
          {t('settings.unit.items')}
        </span>
      </label>
      <label
        class={[
          'input w-40 max-w-full',
          { 'input-error': Boolean(props.errorId) },
        ]}
        hidden={props.followsGlobal}
      >
        <input
          name="max_items"
          type="number"
          inputmode="numeric"
          min={1}
          max={500}
          required
          disabled={props.followsGlobal}
          defaultValue={String(props.value ?? props.global)}
          aria-label={t('feeds.maxItems')}
          aria-invalid={props.errorId ? 'true' : undefined}
          aria-describedby={props.errorId}
        />
        <span class="text-sm text-base-content/60">
          {t('settings.unit.items')}
        </span>
      </label>
    </>
  );
};

const EditorActions = (props: { pending: boolean; onClose: () => void }) => {
  const { t } = useI18n();

  return (
    <div class="modal-action mt-2 flex-wrap border-t border-base-300 pt-4">
      <button
        type="button"
        class="btn border-base-300 bg-base-100 hover:bg-base-200"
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
