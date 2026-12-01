import { useNavigate } from '@solidjs/router';
import type { JSX } from '@solidjs/web';
import { createSignal, Show } from 'solid-js';
import { login } from '../api/client';
import { ErrorAlert } from '../components/feedback';
import { Logo } from '../components/icons';
import { LanguageSelect, ThemeSwitch } from '../components/preferences';
import { useI18n } from '../i18n';

export const Login = () => (
  <div class="flex min-h-dvh flex-col bg-linear-to-br from-base-200 via-base-100 to-primary/10">
    <header class="flex justify-end gap-2 p-4">
      <LanguageSelect class="w-36" />
      <ThemeSwitch />
    </header>
    <main class="grid flex-1 place-items-center px-4 pb-16">
      <LoginForm />
    </main>
  </div>
);

const LoginForm = () => {
  const { t } = useI18n();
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
      class="card w-full max-w-sm border border-base-300 bg-base-100 shadow-xl"
      onSubmit={(event) => void submit(event)}
    >
      <div class="card-body gap-5">
        <div class="grid justify-items-center gap-3 text-center">
          <Logo class="size-12" />
          <h1 class="text-2xl font-semibold tracking-tight">
            {t('login.title')}
          </h1>
          <p class="text-sm text-base-content/70">{t('login.subtitle')}</p>
        </div>
        <Show when={error()}>
          {(failure) => <ErrorAlert error={failure()} />}
        </Show>
        <label class="floating-label">
          <span>{t('login.password')}</span>
          <input
            class="input input-lg w-full"
            name="password"
            type="password"
            placeholder={t('login.password')}
            autocomplete="current-password"
            required
            disabled={pending()}
          />
        </label>
        <button
          class="btn btn-primary btn-lg"
          type="submit"
          disabled={pending()}
        >
          <Show when={pending()}>
            <span class="loading loading-spinner loading-sm" />
          </Show>
          {pending() ? t('login.pending') : t('login.submit')}
        </button>
      </div>
    </form>
  );
};
