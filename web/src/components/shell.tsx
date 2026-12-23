import { useLocation, useNavigate } from '@solidjs/router';
import {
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
import { AsyncBoundary } from './feedback';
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

const useAccount = () => {
  const navigate = useNavigate();
  const { translateError } = useI18n();
  const toast = useToast();
  const signal = usePageSignal();
  const [pending, setPending] = createSignal(false, { name: 'logout pending' });
  const signOut = async () => {
    if (pending() || !(await confirmLeave()) || signal.aborted) return;

    setPending(true);
    try {
      await logout(signal);
      signal.throwIfAborted();
      navigate('/login', { replace: true });
    } catch (failure) {
      if (signal.aborted) return;

      toast.show(() => translateError(failure), 'error');
    } finally {
      setPending(false);
    }
  };

  return { pending, signOut: () => void signOut() };
};

const Shell = (props: ParentProps) => {
  const location = useLocation();
  const scriptPage = () => location.pathname.startsWith('/scripts/');

  return (
    <div
      class={[
        'flex min-h-dvh flex-col bg-base-200',
        { 'workbench:h-dvh': scriptPage() },
      ]}
    >
      <TopBar />
      <main
        class={
          scriptPage()
            ? 'flex min-w-0 flex-1 flex-col workbench:min-h-0'
            : 'mx-auto w-full max-w-6xl px-4 py-8 sm:px-8'
        }
      >
        <ClockProvider>{props.children}</ClockProvider>
      </main>
    </div>
  );
};

const TopBar = () => {
  const { t } = useI18n();

  return (
    <header class="sticky top-0 z-20 flex h-14 shrink-0 items-center gap-2 border-b border-base-300 bg-base-100 px-3 sm:gap-6 sm:px-5">
      <div class="flex items-center gap-2">
        <Logo />
        <span class="hidden text-lg font-semibold tracking-tight md:inline">
          {t('app.name')}
        </span>
      </div>
      <Navigation />
      <PreferencesPopover />
    </header>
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

const Navigation = () => {
  const location = useLocation();
  const { t } = useI18n();
  const section = () =>
    location.pathname.startsWith('/scripts/')
      ? '/'
      : location.pathname.replace(/\/$/, '') || '/';

  return (
    <nav class="h-full" aria-label={t('nav.label')}>
      <ul class="flex h-full">
        <For each={sections}>
          {(item) => (
            <li>
              <a
                href={item.href}
                title={t(item.label)}
                class={[
                  'flex h-full min-h-11 min-w-11 items-center justify-center gap-2 border-b-2 sm:px-3',
                  section() === item.href
                    ? 'border-primary font-medium text-primary'
                    : 'border-transparent text-base-content/70 hover:text-base-content',
                ]}
                aria-current={section() === item.href ? 'page' : undefined}
              >
                <Icon name={item.icon} class="size-5 shrink-0" />
                <span class="sr-only sm:not-sr-only">{t(item.label)}</span>
              </a>
            </li>
          )}
        </For>
      </ul>
    </nav>
  );
};

const PreferencesPopover = () => {
  const { t } = useI18n();
  const id = createUniqueId();
  let trigger: HTMLButtonElement | undefined;

  return (
    <>
      <button
        ref={trigger}
        type="button"
        class="btn btn-ghost btn-square ms-auto size-11 [anchor-name:--preferences]"
        aria-label={t('nav.preferences')}
        popovertarget={id}
      >
        <Icon name="sliders" class="size-5" />
      </button>
      <fieldset
        id={id}
        aria-label={t('nav.preferences')}
        popover="auto"
        class="fixed inset-auto mx-0 my-2.5 w-72 max-w-[calc(100vw-1.5rem)] rounded-box border border-base-300 bg-base-100 p-3 text-base-content shadow-lg [position-anchor:--preferences] [position-area:bottom_span-left] not-supports-[position-area:bottom]:top-14 not-supports-[position-area:bottom]:right-3"
      >
        <Preferences />
        <hr class="my-2 border-base-300" />
        <Logout popover={id} beforeSignOut={() => trigger?.focus()} />
      </fieldset>
    </>
  );
};

const Logout = (props: { popover: string; beforeSignOut: () => void }) => {
  const { t } = useI18n();
  const account = useAccount();

  return (
    <button
      type="button"
      popovertarget={props.popover}
      popovertargetaction="hide"
      class="btn btn-ghost -mx-2 w-[calc(100%+1rem)] justify-start px-2"
      disabled={account.pending()}
      aria-busy={account.pending() ? 'true' : 'false'}
      onClick={() => {
        props.beforeSignOut();
        account.signOut();
      }}
    >
      <Show
        when={!account.pending()}
        fallback={
          <span class="loading loading-spinner loading-sm" aria-hidden="true" />
        }
      >
        <Icon name="logout" class="size-5" />
      </Show>
      {t('nav.logout')}
    </button>
  );
};
