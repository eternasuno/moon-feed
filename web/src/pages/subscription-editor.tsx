import type { JSX } from '@solidjs/web';
import {
  createSignal,
  createUniqueId,
  onCleanup,
  onSettled,
  Show,
} from 'solid-js';
import { create, update } from '../api/subscriptions';
import type { Subscription, SubscriptionInput } from '../api/types';
import { ErrorAlert } from '../components/feedback';
import {
  fieldError,
  formError,
  OverridableNumberField,
  TextField,
} from '../components/form-fields';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';

type EditorProps = {
  subscription?: Subscription;
  defaultMaxItems: number;
  onClose: () => void;
  onSaved: () => void;
};

const readInput = (data: FormData): SubscriptionInput => {
  const url = String(data.get('url')).trim();
  const name = String(data.get('name')).trim();
  const maxItems = data.get('max_items');

  return {
    url,
    name: name || undefined,
    max_items: maxItems === null ? null : Number(maxItems),
  };
};

const useSaveSubscription = (props: EditorProps) => {
  const { t } = useI18n();
  const toast = useToast();
  const [pending, setPending] = createSignal(false, {
    name: 'saving subscription',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'save subscription error',
  });
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const saveInput = async (input: SubscriptionInput) => {
    const subscription = props.subscription;
    setPending(true);
    setError(null);
    const save = subscription
      ? update(subscription.id, input, controller.signal)
      : create(input, controller.signal);
    try {
      await save;
    } catch (failure) {
      if (!controller.signal.aborted) setError(failure);

      return;
    } finally {
      setPending(false);
    }

    if (controller.signal.aborted) return;

    props.onClose();
    toast.show(t('subscriptions.saved'));
    props.onSaved();
  };

  const submit: JSX.EventHandler<HTMLFormElement, SubmitEvent> = (event) => {
    event.preventDefault();
    if (pending()) return;

    void saveInput(readInput(new FormData(event.currentTarget)));
  };

  return { pending, error, clearError: () => setError(null), submit };
};

export const SubscriptionEditor = (props: EditorProps) => {
  const { t } = useI18n();
  const titleId = createUniqueId();
  let dialog: HTMLDialogElement | undefined;
  let form: HTMLFormElement | undefined;
  const save = useSaveSubscription(props);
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
        if (!save.pending()) props.onClose();
      }}
    >
      <form
        ref={form}
        class="modal-box grid gap-4"
        onSubmit={save.submit}
        onInput={save.clearError}
      >
        <h2 id={titleId} class="text-lg font-semibold">
          {t(props.subscription ? 'subscriptions.edit' : 'subscriptions.add')}
        </h2>
        <Show when={formError(save.error(), form)}>
          {(error) => <ErrorAlert error={error()} />}
        </Show>
        <SubscriptionFields
          subscription={props.subscription}
          defaultMaxItems={props.defaultMaxItems}
          error={save.error()}
          pending={save.pending()}
        />
        <div class="modal-action">
          <button
            type="button"
            class="btn btn-ghost"
            disabled={save.pending()}
            onClick={() => props.onClose()}
          >
            {t('confirm.cancel')}
          </button>
          <button
            type="submit"
            class="btn btn-primary"
            disabled={save.pending()}
          >
            {t(save.pending() ? 'subscriptions.saving' : 'subscriptions.save')}
          </button>
        </div>
      </form>
    </dialog>
  );
};

const SubscriptionFields = (props: {
  subscription?: Subscription;
  defaultMaxItems: number;
  error: unknown;
  pending: boolean;
}) => {
  const { t } = useI18n();

  return (
    <fieldset class="grid gap-4" disabled={props.pending}>
      <TextField
        type="url"
        name="url"
        label={t('subscriptions.url')}
        value={props.subscription?.url ?? ''}
        error={fieldError(props.error, 'url')}
        required
      />
      <TextField
        name="name"
        label={t('subscriptions.name')}
        value={props.subscription?.name ?? ''}
        error={fieldError(props.error, 'name')}
      />
      <OverridableNumberField
        name="max_items"
        label={t('subscriptions.maxItems')}
        value={props.subscription?.max_items ?? null}
        global={props.defaultMaxItems}
        unit={t('settings.unit.items')}
        min={1}
        max={500}
        error={fieldError(props.error, 'max_items')}
      />
    </fieldset>
  );
};
