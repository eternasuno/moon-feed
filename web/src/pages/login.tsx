import { useNavigate } from '@solidjs/router';
import type { JSX } from '@solidjs/web';
import { createSignal, Show } from 'solid-js';
import { login } from '../api';
import { LanguageToggle } from '../components/layout';
import { useI18n } from '../i18n';

export const Login = () => (
  <div class="flex min-h-dvh flex-col bg-base-200">
    <header class="flex justify-end px-4 py-3 sm:px-6">
      <LanguageToggle />
    </header>
    <main class="grid flex-1 place-items-center px-4 pb-12">
      <LoginForm />
    </main>
  </div>
);

const LoginForm = () => {
  const { t, translateError } = useI18n();
  const navigate = useNavigate();
  const [pending, setPending] = createSignal(false, { name: 'login pending' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'login error',
  });
  const submit: JSX.EventHandler<HTMLFormElement, SubmitEvent> = async (
    event
  ) => {
    event.preventDefault();
    const password = String(new FormData(event.currentTarget).get('password'));
    setPending(true);
    setError(null);
    try {
      await login(password);
      navigate('/', { replace: true });
    } catch (failure) {
      setError(failure);
    } finally {
      setPending(false);
    }
  };

  return (
    <form
      class="card w-full max-w-sm border border-base-300 bg-base-100 shadow-sm"
      onSubmit={(event) => void submit(event)}
    >
      <div class="card-body gap-4">
        <h1 class="text-2xl font-semibold tracking-tight">
          {t('login.title')}
        </h1>
        <Show when={error()}>
          <p role="alert" class="alert alert-error">
            {translateError(error())}
          </p>
        </Show>
        <label class="fieldset" for="password">
          <span class="text-sm font-medium">{t('login.password')}</span>
          <input
            class="input w-full"
            id="password"
            name="password"
            type="password"
            autocomplete="current-password"
            required
            disabled={pending()}
          />
        </label>
        <button class="btn btn-primary" type="submit" disabled={pending()}>
          {pending() ? t('login.pending') : t('login.submit')}
        </button>
      </div>
    </form>
  );
};
