import { useNavigate } from '@solidjs/router';
import type { JSX } from '@solidjs/web';
import { createSignal, Show } from 'solid-js';
import { ApiError, login } from '../api/client';
import { ErrorAlert } from '../components/feedback';
import { Logo } from '../components/icons';
import { Preferences } from '../components/preferences';
import { SaveButtonContent } from '../components/save-button-content';
import { useI18n } from '../i18n';
import { usePageSignal } from '../resources';

export const Login = () => {
  const { t } = useI18n();

  return (
    <main class="grid min-h-dvh grid-rows-[auto_1fr] bg-base-200">
      <header class="flex flex-wrap justify-end gap-1 px-4 py-3 sm:px-8">
        <Preferences placement="below" />
      </header>
      <div class="grid place-items-center px-4 pt-8 pb-16">
        <section class="card card-border w-full max-w-md bg-base-100">
          <div class="card-body gap-6 p-6 sm:p-9">
            <div class="flex items-center gap-3 font-semibold">
              <Logo />
              {t('app.name')}
            </div>
            <div class="grid gap-1">
              <h1 class="text-2xl font-semibold tracking-tight">
                {t('login.title')}
              </h1>
              <p class="text-base-content/75">{t('login.subtitle')}</p>
            </div>
            <LoginForm />
          </div>
        </section>
      </div>
    </main>
  );
};

const LoginForm = () => {
  const { t } = useI18n();
  const navigate = useNavigate();
  const signal = usePageSignal();
  const [pending, setPending] = createSignal(false, { name: 'login pending' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'login error',
  });
  const signIn = async (password: string) => {
    setError(null);
    setPending(true);
    try {
      await login(password, signal);
      signal.throwIfAborted();
      navigate('/', { replace: true });
    } catch (failure) {
      if (signal.aborted) return;

      setError(failure);
    } finally {
      setPending(false);
    }
  };
  const submit: JSX.EventHandler<HTMLFormElement, SubmitEvent> = (event) => {
    event.preventDefault();
    if (pending()) return;

    const password = new FormData(event.currentTarget).get('password');
    if (typeof password === 'string') void signIn(password);
  };

  return (
    <form
      class="grid gap-4"
      aria-busy={pending() ? 'true' : 'false'}
      onSubmit={(event) => void submit(event)}
    >
      <PasswordField
        error={error()}
        pending={pending()}
        clearError={() => setError(null)}
      />
      <button class="btn btn-primary w-full" type="submit" disabled={pending()}>
        <SaveButtonContent
          idleLabel={t('login.submit')}
          pendingLabel={t('login.pending')}
          pending={pending()}
          pendingClass="justify-center"
        />
      </button>
    </form>
  );
};

const PasswordField = (props: {
  error: unknown;
  pending: boolean;
  clearError: () => void;
}) => {
  const { t } = useI18n();
  const invalid = () =>
    props.error instanceof ApiError && props.error.field === 'password';

  return (
    <div class="grid gap-2">
      <label for="login-password" class="font-medium">
        {t('login.password')}
      </label>
      <input
        id="login-password"
        class={['input w-full', { 'input-error': invalid() }]}
        name="password"
        type="password"
        autocomplete="current-password"
        aria-invalid={invalid() ? 'true' : undefined}
        aria-describedby={invalid() ? 'login-error' : undefined}
        required
        disabled={props.pending}
        onInput={() => props.clearError()}
      />
      <Show when={props.error}>
        {(error) => (
          <div id="login-error">
            <ErrorAlert error={error()} />
          </div>
        )}
      </Show>
    </div>
  );
};
