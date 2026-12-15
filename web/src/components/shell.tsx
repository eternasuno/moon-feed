import { useLocation, useNavigate } from '@solidjs/router';
import {
  createEffect,
  createMemo,
  createSignal,
  createUniqueId,
  For,
  onSettled,
  type ParentProps,
  Show,
} from 'solid-js';
import { ApiError, getSession, logout } from '../api/client';
import { type MessageKey, useI18n } from '../i18n';
import { usePageSignal } from '../resources';
import { AsyncBoundary, ErrorAlert } from './feedback';
import { Icon, type IconName, Logo } from './icons';
import { confirmLeave } from './leave-guard';
import { Preferences } from './preferences';
import { ClockProvider } from './time';
import { useToast } from './toast';

const LoginRedirect = () => {
  const navigate = useNavigate();
  onSettled(() => navigate('/login', { replace: true }));

  return null;
};

const readSession = async () => {
  const signal = usePageSignal();
  try {
    return (await getSession(signal)).authenticated;
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) return false;

    throw error;
  }
};

const SessionGate = (props: ParentProps) => {
  const session = createMemo(readSession, { name: 'session' });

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

type Account = {
  pending: boolean;
  error: unknown;
  signOut: () => void;
};

const useAccount = () => {
  const navigate = useNavigate();
  const { translateError } = useI18n();
  const toast = useToast();
  const signal = usePageSignal();
  const [pending, setPending] = createSignal(false, { name: 'logout pending' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'logout error',
  });
  const signOut = async () => {
    if (pending() || !(await confirmLeave()) || signal.aborted) return;

    setError(null);
    setPending(true);
    try {
      await logout(signal);
      signal.throwIfAborted();
      navigate('/login', { replace: true });
    } catch (failure) {
      if (signal.aborted) return;

      setError(failure);
      toast.show(() => translateError(failure), 'error');
    } finally {
      setPending(false);
    }
  };

  return { pending, error, signOut: () => void signOut() };
};

const Shell = (props: ParentProps) => {
  const account = useAccount();

  return (
    <div class="flex min-h-dvh bg-base-200">
      <DesktopSidebar pending={account.pending()} signOut={account.signOut} />
      <div class="min-w-0 flex-1">
        <MobileHeader
          pending={account.pending()}
          error={account.error()}
          signOut={account.signOut}
        />
        <main class="mx-auto w-full max-w-7xl px-4 py-6 sm:px-8 lg:py-8">
          <ClockProvider>{props.children}</ClockProvider>
        </main>
      </div>
    </div>
  );
};

const DesktopSidebar = (props: Omit<Account, 'error'>) => {
  const [compact, setCompact] = createSignal(false, {
    name: 'sidebar collapsed',
  });
  const { t } = useI18n();
  const sidebarId = createUniqueId();
  const label = () => t(compact() ? 'nav.expand' : 'nav.collapse');

  return (
    <aside
      class={[
        'sticky top-0 z-10 hidden h-dvh shrink-0 border-e border-base-300 bg-base-100 lg:block [@media(max-height:30rem)]:static [@media(max-height:30rem)]:h-auto',
        compact() ? 'w-16' : 'w-64',
      ]}
    >
      <div class="flex min-h-full flex-col gap-5 px-2 py-4">
        <header
          class={[
            'flex items-center',
            compact() ? 'justify-center' : 'justify-between gap-2 pl-2',
          ]}
        >
          <Show when={!compact()}>
            <Brand />
          </Show>
          <span class="tooltip tooltip-right" data-tip={label()}>
            <button
              class="btn btn-ghost btn-square"
              type="button"
              aria-label={label()}
              aria-expanded={compact() ? 'false' : 'true'}
              aria-controls={sidebarId}
              onClick={() => setCompact((current) => !current)}
            >
              <Show
                when={compact()}
                fallback={<Icon name="collapse" class="size-5" />}
              >
                <Logo />
              </Show>
            </button>
          </span>
        </header>
        <div id={sidebarId} class="flex flex-1 flex-col gap-5">
          <Navigation compact={compact()} />
          <SidebarActions
            compact={compact()}
            pending={props.pending}
            error={null}
            signOut={props.signOut}
          />
        </div>
      </div>
    </aside>
  );
};

const Brand = () => {
  const { t } = useI18n();

  return (
    <div class="flex w-fit items-center gap-3 font-semibold">
      <Logo />
      <span class="text-lg tracking-tight">{t('app.name')}</span>
    </div>
  );
};

const MobileHeader = (props: Account) => {
  const { t } = useI18n();
  const location = useLocation();
  const id = createUniqueId();
  let dialog: HTMLDialogElement | undefined;
  let trigger: HTMLButtonElement | undefined;
  const close = () => dialog?.close();
  createEffect(() => location.pathname, close, {
    name: 'close navigation on route change',
  });
  onSettled(() => {
    const button = trigger;
    if (!button) return;

    const observer = new ResizeObserver(() => {
      if (!button.getClientRects().length) close();
    });
    observer.observe(button);

    return () => observer.disconnect();
  });

  return (
    <header class="navbar sticky top-0 z-20 gap-2 border-b border-base-300 bg-base-100 px-3 lg:hidden">
      <button
        ref={trigger}
        type="button"
        class="btn btn-ghost btn-square"
        aria-label={t('nav.openMenu')}
        aria-haspopup="dialog"
        aria-expanded="false"
        aria-controls={id}
        onClick={(event) => {
          event.currentTarget.focus();
          dialog?.showModal();
          dialog?.querySelector<HTMLButtonElement>('[autofocus]')?.focus();
          event.currentTarget.setAttribute('aria-expanded', 'true');
        }}
      >
        <Icon name="menu" class="size-5" />
      </button>
      <Brand />
      <MobileDrawer
        {...props}
        id={id}
        dialogRef={(element) => {
          dialog = element;
        }}
        onClose={() => trigger?.setAttribute('aria-expanded', 'false')}
        close={close}
      />
    </header>
  );
};

const MobileDrawer = (
  props: Account & {
    id: string;
    dialogRef: (element: HTMLDialogElement) => void;
    onClose: () => void;
    close: () => void;
  }
) => {
  const { t } = useI18n();

  return (
    <dialog
      id={props.id}
      ref={props.dialogRef}
      class="modal modal-start"
      aria-label={t('nav.label')}
      onClose={() => props.onClose()}
      onCancel={(event) => {
        if (props.pending) event.preventDefault();
      }}
    >
      <div class="modal-box w-72 max-w-[calc(100%-2rem)] p-0">
        <div class="flex min-h-dvh flex-col gap-5 p-4">
          <div class="flex items-center justify-between gap-2">
            <Brand />
            <form method="dialog">
              <button
                type="submit"
                class="btn btn-ghost btn-square"
                aria-label={t('nav.closeMenu')}
                disabled={props.pending}
                autofocus
              >
                <Icon name="close" class="size-5" />
              </button>
            </form>
          </div>
          <Navigation onNavigate={props.close} />
          <SidebarActions
            pending={props.pending}
            error={props.error}
            signOut={props.signOut}
          />
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" aria-hidden="true">
        <button type="submit" tabindex="-1" disabled={props.pending}>
          {t('nav.closeMenu')}
        </button>
      </form>
    </dialog>
  );
};

const sections = [
  { href: '/', icon: 'home', label: 'nav.home' },
  { href: '/feeds', icon: 'rss', label: 'nav.feeds' },
  { href: '/tokens', icon: 'key', label: 'nav.tokens' },
  { href: '/settings', icon: 'settings', label: 'nav.settings' },
] as const satisfies ReadonlyArray<{
  href: string;
  icon: IconName;
  label: MessageKey;
}>;

const Navigation = (props: { compact?: boolean; onNavigate?: () => void }) => {
  const location = useLocation();
  const { t } = useI18n();
  const section = () =>
    location.pathname.startsWith('/scripts/')
      ? '/'
      : location.pathname.replace(/\/$/, '') || '/';

  return (
    <nav aria-label={t('nav.label')}>
      <ul class="menu w-full gap-1 p-0">
        <For each={sections}>
          {(item) => (
            <li
              class={['w-full', { 'tooltip tooltip-right': props.compact }]}
              data-tip={props.compact ? t(item.label) : undefined}
            >
              <a
                href={item.href}
                class={[
                  'flex min-h-11 items-center gap-3',
                  {
                    'bg-primary/10 font-medium text-primary hover:bg-primary/15':
                      section() === item.href,
                    'w-full justify-center px-0': props.compact,
                  },
                ]}
                aria-current={section() === item.href ? 'page' : undefined}
                onClick={() => props.onNavigate?.()}
              >
                <Icon name={item.icon} class="size-5 shrink-0" />
                <span class={props.compact ? 'sr-only' : undefined}>
                  {t(item.label)}
                </span>
              </a>
            </li>
          )}
        </For>
      </ul>
    </nav>
  );
};

const SidebarActions = (props: Account & { compact?: boolean }) => {
  const { t } = useI18n();

  return (
    <div
      class={[
        'mt-auto grid gap-1 border-t border-base-300 pt-3',
        { 'justify-items-center': props.compact },
      ]}
    >
      <Preferences
        placement={props.compact ? 'beside' : 'above'}
        compact={props.compact}
      />
      <div
        class={['min-w-0', { 'tooltip tooltip-right': props.compact }]}
        data-tip={props.compact ? t('nav.logout') : undefined}
      >
        <button
          type="button"
          class={[
            'btn btn-ghost',
            props.compact ? 'btn-square' : 'w-full justify-start',
          ]}
          disabled={props.pending}
          aria-busy={props.pending ? 'true' : 'false'}
          onClick={() => props.signOut()}
        >
          <Show
            when={!props.pending}
            fallback={
              <span
                class="loading loading-spinner loading-sm"
                aria-hidden="true"
              />
            }
          >
            <Icon name="logout" class="size-5" />
          </Show>
          <span class={props.compact ? 'sr-only' : undefined}>
            {t('nav.logout')}
          </span>
        </button>
      </div>
      <Show when={props.error}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
    </div>
  );
};
