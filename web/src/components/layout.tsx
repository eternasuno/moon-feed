import { useLocation, useNavigate } from '@solidjs/router';
import {
  createMemo,
  createSignal,
  Errored,
  Loading,
  onCleanup,
  onSettled,
  type ParentProps,
  Show,
} from 'solid-js';
import { ApiError, getSession, logout } from '../api';
import { useI18n } from '../i18n';

export const LanguageToggle = () => {
  const { locale, setLocale, t } = useI18n();

  return (
    <button
      class="btn btn-ghost btn-sm"
      type="button"
      lang={locale() === 'zh' ? 'en' : 'zh'}
      onClick={() => setLocale(locale() === 'zh' ? 'en' : 'zh')}
    >
      {t('language.toggle')}
    </button>
  );
};

export const LoadingStatus = () => {
  const { t } = useI18n();

  return (
    <p class="p-6 text-center" role="status">
      {t('app.loading')}
    </p>
  );
};

export const LoadError = (props: { error: unknown; retry: () => void }) => {
  const { t, translateError } = useI18n();

  return (
    <div class="mx-auto flex max-w-lg flex-wrap items-center gap-3 p-6">
      <p role="alert" class="alert alert-error flex-1">
        {translateError(props.error)}
      </p>
      <button class="btn" type="button" onClick={props.retry}>
        {t('app.retry')}
      </button>
    </div>
  );
};

const LoginRedirect = () => {
  const navigate = useNavigate();
  onSettled(() => navigate('/login', { replace: true }));

  return null;
};

const readSession = async () => {
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  try {
    return (await getSession(controller.signal)).authenticated;
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return false;
    }

    throw error;
  }
};

const SessionContent = (props: ParentProps) => {
  const location = useLocation();
  const session = createMemo(
    () => (location.pathname === '/login' ? false : readSession()),
    { name: 'session' }
  );

  return (
    <Show when={session()} fallback={<LoginRedirect />}>
      <Layout>{props.children}</Layout>
    </Show>
  );
};

export const AuthenticatedLayout = (props: ParentProps) => (
  <Errored
    fallback={(error, reset) => <LoadError error={error()} retry={reset} />}
  >
    <Loading fallback={<LoadingStatus />}>
      <SessionContent>{props.children}</SessionContent>
    </Loading>
  </Errored>
);

const LogoutButton = () => {
  const navigate = useNavigate();
  const { t, translateError } = useI18n();
  const [pending, setPending] = createSignal(false, { name: 'logout pending' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'logout error',
  });
  const signOut = async () => {
    setPending(true);
    setError(null);
    try {
      await logout();
      navigate('/login', { replace: true });
    } catch (failure) {
      setError(failure);
    } finally {
      setPending(false);
    }
  };

  return (
    <div>
      <button
        class="btn btn-outline btn-sm"
        type="button"
        disabled={pending()}
        onClick={() => void signOut()}
      >
        {t('nav.logout')}
      </button>
      <Show when={error()}>
        <p
          class="alert alert-error absolute end-4 top-full z-10 mt-2 max-w-xs"
          role="alert"
        >
          {translateError(error())}
        </p>
      </Show>
    </div>
  );
};

const Layout = (props: ParentProps) => {
  const { t } = useI18n();

  return (
    <div class="min-h-dvh bg-base-200">
      <header class="border-b border-base-300 bg-base-100">
        <nav
          class="navbar relative mx-auto max-w-5xl flex-wrap justify-between gap-2 px-4 sm:px-6"
          aria-label={t('nav.label')}
        >
          <div class="flex flex-wrap items-center gap-2 sm:gap-5">
            <a href="/" class="text-lg font-bold tracking-tight">
              {t('app.name')}
            </a>
            <ul class="menu menu-horizontal flex-wrap p-0">
              <li>
                <a href="/" class="aria-[current=page]:menu-active">
                  {t('nav.feeds')}
                </a>
              </li>
              <li>
                <a href="/settings" class="aria-[current=page]:menu-active">
                  {t('nav.settings')}
                </a>
              </li>
            </ul>
          </div>
          <div class="flex items-center gap-2">
            <LanguageToggle />
            <LogoutButton />
          </div>
        </nav>
      </header>
      <main class="mx-auto max-w-5xl px-4 py-8 sm:px-6 sm:py-12">
        {props.children}
      </main>
    </div>
  );
};
