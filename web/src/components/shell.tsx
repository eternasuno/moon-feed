import { useLocation, useNavigate } from '@solidjs/router';
import {
  createMemo,
  createSignal,
  onCleanup,
  onSettled,
  type ParentProps,
  Show,
} from 'solid-js';
import { ApiError, getSession, logout } from '../api/client';
import { useI18n } from '../i18n';
import { AsyncBoundary } from './feedback';
import { Icon, type IconName, Logo } from './icons';
import { LanguageSelect, ThemeSwitch } from './preferences';
import { useToast } from './toast';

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

const SessionGate = (props: ParentProps) => {
  const location = useLocation();
  const session = createMemo(
    () => (location.pathname === '/login' ? false : readSession()),
    { name: 'session' }
  );

  return (
    <Show when={session()} fallback={<LoginRedirect />}>
      <Shell>{props.children}</Shell>
    </Show>
  );
};

export const AuthenticatedLayout = (props: ParentProps) => (
  <AsyncBoundary>
    <SessionGate>{props.children}</SessionGate>
  </AsyncBoundary>
);

const Shell = (props: ParentProps) => (
  <div class="flex min-h-dvh bg-base-200">
    <Sidebar
      class="sticky top-0 hidden h-dvh shrink-0 overflow-y-auto border-e lg:flex"
      onNavigate={() => undefined}
    />
    <div class="flex min-w-0 flex-1 flex-col">
      <MobileHeader />
      <main class="mx-auto w-full max-w-6xl flex-1 px-4 py-6 sm:px-8 sm:py-10">
        {props.children}
      </main>
    </div>
  </div>
);

const MobileHeader = () => {
  const { t } = useI18n();
  const [open, setOpen] = createSignal(false, { name: 'mobile menu open' });
  let dialog: HTMLDialogElement | undefined;
  const close = () => dialog?.close();

  return (
    <header class="navbar sticky top-0 z-30 gap-2 border-b border-base-300 bg-base-100/90 backdrop-blur lg:hidden">
      <button
        type="button"
        class="btn btn-square btn-ghost"
        aria-label={t('nav.openMenu')}
        aria-haspopup="dialog"
        aria-expanded={open() ? 'true' : 'false'}
        onClick={() => {
          setOpen(true);
          dialog?.showModal();
        }}
      >
        <Icon name="menu" class="size-5" />
      </button>
      <a href="/" class="flex items-center gap-2 font-semibold">
        <Logo class="size-7" />
        {t('app.name')}
      </a>
      <dialog
        ref={dialog}
        class="modal modal-start"
        aria-label={t('nav.label')}
        onClose={() => setOpen(false)}
      >
        <Show when={open()}>
          <div class="modal-box h-dvh max-h-none w-72 max-w-none rounded-none p-0">
            <Sidebar class="flex min-h-full" onNavigate={close} />
          </div>
        </Show>
        <form method="dialog" class="modal-backdrop">
          <button type="submit">{t('nav.closeMenu')}</button>
        </form>
      </dialog>
    </header>
  );
};

const sectionOf = (pathname: string) => {
  if (pathname === '/subscriptions') return 'subscriptions';
  if (pathname === '/settings') return 'settings';

  return 'home';
};

const Sidebar = (props: { class?: string; onNavigate: () => void }) => {
  const { t } = useI18n();
  const location = useLocation();
  const section = () => sectionOf(location.pathname);

  return (
    <aside
      class={[
        'w-72 flex-col gap-6 border-base-300 bg-base-100 p-4',
        props.class ?? 'flex',
      ]}
    >
      <a href="/" class="flex items-center gap-3 px-2 pt-2">
        <Logo />
        <span class="grid leading-tight">
          <span class="text-lg font-bold tracking-tight">{t('app.name')}</span>
          <span class="text-xs text-base-content/60">{t('app.tagline')}</span>
        </span>
      </a>
      <nav aria-label={t('nav.label')}>
        <ul class="menu w-full gap-1 p-0">
          <NavLink
            href="/"
            icon="list"
            label={t('nav.home')}
            active={section() === 'home'}
            onNavigate={props.onNavigate}
          />
          <NavLink
            href="/subscriptions"
            icon="rss"
            label={t('nav.subscriptions')}
            active={section() === 'subscriptions'}
            onNavigate={props.onNavigate}
          />
          <NavLink
            href="/settings"
            icon="settings"
            label={t('nav.settings')}
            active={section() === 'settings'}
            onNavigate={props.onNavigate}
          />
        </ul>
      </nav>
      <div class="mt-auto grid gap-3 border-t border-base-300 pt-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <LanguageSelect class="w-36" />
          <ThemeSwitch />
        </div>
        <LogoutButton />
      </div>
    </aside>
  );
};

const NavLink = (props: {
  href: string;
  icon: IconName;
  label: string;
  active: boolean;
  onNavigate: () => void;
}) => (
  <li>
    <a
      href={props.href}
      class={['gap-3', { 'menu-active': props.active }]}
      aria-current={props.active ? 'page' : undefined}
      onClick={() => props.onNavigate()}
    >
      <Icon name={props.icon} class="size-5" />
      {props.label}
    </a>
  </li>
);

const LogoutButton = () => {
  const navigate = useNavigate();
  const { t, translateError } = useI18n();
  const toast = useToast();
  const [pending, setPending] = createSignal(false, { name: 'logout pending' });
  const signOut = async () => {
    setPending(true);
    try {
      await logout();
      navigate('/login', { replace: true });
    } catch (failure) {
      toast.show(translateError(failure), 'error');
    } finally {
      setPending(false);
    }
  };

  return (
    <button
      class="btn btn-ghost btn-sm justify-start"
      type="button"
      disabled={pending()}
      onClick={() => void signOut()}
    >
      <Icon name="logout" />
      {t('nav.logout')}
    </button>
  );
};
