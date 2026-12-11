import type { JSX } from '@solidjs/web';
import { createSignal, createUniqueId, onSettled, Show } from 'solid-js';
import { create } from '../api/tokens';
import type { ApiTokenInput } from '../api/types';
import { ModalDialog } from '../components/confirm-dialog';
import { CopyButton, ErrorAlert } from '../components/feedback';
import {
  FieldError,
  fieldError,
  formError,
  TextField,
} from '../components/form-fields';
import { SaveButtonContent } from '../components/save-button-content';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { usePageSignal } from '../resources';

const hourMs = 3_600_000;

const dayMs = 86_400_000;

const useCreateToken = () => {
  const { t } = useI18n();
  const { show } = useToast();
  const signal = usePageSignal();
  const [pending, setPending] = createSignal(false, { name: 'creating token' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'create token error',
  });
  const [token, setToken] = createSignal<string | null>(null, {
    name: 'created token',
  });
  const save = async (input: ApiTokenInput) => {
    setPending(true);
    setError(null);
    try {
      const created = await create(input, signal);
      signal.throwIfAborted();
      setToken(created.token);
      show(() => t('tokens.created'));
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      if (!signal.aborted) setPending(false);
    }
  };

  const submit: JSX.EventHandler<HTMLFormElement, SubmitEvent> = (event) => {
    event.preventDefault();
    if (pending()) return;

    const data = new FormData(event.currentTarget);
    const expiry = data.get('expires_at');
    void save({
      name: String(data.get('name')).trim(),
      expires_at: expiry === 'never' ? null : Date.now() + Number(expiry),
    });
  };

  return { token, pending, error, submit, clearError: () => setError(null) };
};

export const TokenCreate = (props: {
  onClose: () => void;
  onCreated: () => void;
}) => {
  const { t } = useI18n();
  const creation = useCreateToken();
  const close = () => {
    if (creation.token() === null) props.onClose();
    else props.onCreated();
  };

  return (
    <ModalDialog
      open
      title={t(creation.token() === null ? 'tokens.create' : 'tokens.created')}
      pending={creation.pending()}
      onClose={close}
    >
      <Show
        when={creation.token()}
        fallback={<TokenForm creation={creation} onClose={close} />}
      >
        {(token) => <TokenResult token={token()} onClose={close} />}
      </Show>
    </ModalDialog>
  );
};

const TokenForm = (props: {
  creation: ReturnType<typeof useCreateToken>;
  onClose: () => void;
}) => {
  const { t } = useI18n();
  let form: HTMLFormElement | undefined;

  return (
    <form
      ref={form}
      class="grid min-w-0 gap-4"
      onSubmit={props.creation.submit}
      onInput={props.creation.clearError}
    >
      <fieldset disabled={props.creation.pending()} class="grid min-w-0 gap-4">
        <TextField
          name="name"
          label={t('tokens.name')}
          value=""
          required
          error={fieldError(props.creation.error(), 'name')}
        />
        <ExpiryField error={fieldError(props.creation.error(), 'expires_at')} />
      </fieldset>
      <Show when={formError(props.creation.error(), form)}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
      <CreateActions
        pending={props.creation.pending()}
        onClose={props.onClose}
      />
    </form>
  );
};

const ExpiryField = (props: { error: unknown }) => {
  const { t } = useI18n();
  const id = createUniqueId();
  const [never, setNever] = createSignal(false, { name: 'no token expiry' });

  return (
    <fieldset
      class="grid gap-2"
      aria-invalid={props.error ? 'true' : undefined}
      aria-describedby={props.error ? id : undefined}
    >
      <legend class="pb-2 text-sm font-medium">{t('tokens.expiry')}</legend>
      <div class="flex flex-wrap gap-x-4 gap-y-2">
        <label class="label text-base-content">
          <input
            type="radio"
            name="expires_at"
            value={hourMs}
            class="radio radio-sm"
            onChange={() => setNever(false)}
          />
          {t('tokens.hour')}
        </label>
        <label class="label text-base-content">
          <input
            type="radio"
            name="expires_at"
            value={dayMs}
            class="radio radio-sm"
            checked
            onChange={() => setNever(false)}
          />
          {t('tokens.day')}
        </label>
        <label class="label text-base-content">
          <input
            type="radio"
            name="expires_at"
            value="never"
            class="radio radio-sm"
            onChange={() => setNever(true)}
          />
          {t('tokens.neverExpires')}
        </label>
      </div>
      <Show when={never()}>
        <p class="alert alert-warning alert-soft" role="status">
          {t('tokens.neverWarning')}
        </p>
      </Show>
      <FieldError error={props.error} id={id} />
    </fieldset>
  );
};

const CreateActions = (props: { pending: boolean; onClose: () => void }) => {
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
        <SaveButtonContent
          idleLabel={t('tokens.create')}
          pendingLabel={t('tokens.creating')}
          pending={props.pending}
          pendingClass="justify-center"
        />
      </button>
    </div>
  );
};

const TokenResult = (props: { token: string; onClose: () => void }) => {
  const { t } = useI18n();

  return (
    <>
      <SecretField token={props.token} />
      <ApiExample />
      <div class="modal-action mt-2">
        <button type="button" class="btn btn-primary" onClick={props.onClose}>
          {t('tokens.done')}
        </button>
      </div>
    </>
  );
};

const SecretField = (props: { token: string }) => {
  const { t } = useI18n();
  const id = createUniqueId();
  let input: HTMLInputElement | undefined;
  onSettled(() => input?.focus());

  return (
    <div class="grid min-w-0 gap-2">
      <p id={`${id}-warning`} class="alert alert-warning alert-soft">
        {t('tokens.secretWarning')}
      </p>
      <label for={id} class="text-sm font-medium">
        {t('tokens.secret')}
      </label>
      <div class="flex items-center gap-2">
        <input
          ref={input}
          id={id}
          class="input min-w-0 flex-1 font-mono"
          value={props.token}
          readonly
          aria-describedby={`${id}-warning`}
        />
        <CopyButton text={props.token} label={t('tokens.copySecret')} />
      </div>
    </div>
  );
};

const ApiExample = () => {
  const { t } = useI18n();
  const base = `${location.origin}/external/api/v1`;
  const command = `curl -sS -H "Authorization: Bearer $MOONFEED_TOKEN" ${base}/scripts`;

  return (
    <dl class="grid min-w-0 gap-3 text-sm">
      <div>
        <dt class="font-medium">{t('tokens.baseUrl')}</dt>
        <dd class="wrap-anywhere font-mono">{base}</dd>
      </div>
      <div>
        <dt class="font-medium">{t('tokens.example')}</dt>
        <dd class="flex items-start gap-2">
          <code class="min-w-0 flex-1 wrap-anywhere rounded-box bg-base-200 p-3">
            {command}
          </code>
          <CopyButton text={command} label={t('tokens.copyExample')} />
        </dd>
      </div>
    </dl>
  );
};
