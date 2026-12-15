import {
  createContext,
  createEffect,
  createSignal,
  For,
  onCleanup,
  type ParentProps,
  useContext,
} from 'solid-js';
import { useI18n } from '../i18n';

type Tone = 'success' | 'error';

type Toast = { id: number; message: string | (() => string); tone: Tone };

type Toaster = { show: (message: Toast['message'], tone?: Tone) => void };

const ToastContext = createContext<Toaster>();

const toastDuration = 4000;

export const ToastProvider = (props: ParentProps) => {
  const [toasts, setToasts] = createSignal<Array<Toast>>([], {
    name: 'toasts',
  });
  const timers = new Map<number, number>();
  let nextId = 0;
  onCleanup(() => {
    for (const timer of timers.values()) {
      window.clearTimeout(timer);
    }
  });

  const dismiss = (id: number) => {
    window.clearTimeout(timers.get(id));
    timers.delete(id);
    setToasts((list) => list.filter((toast) => toast.id !== id));
  };

  const show: Toaster['show'] = (message, tone = 'success') => {
    nextId += 1;
    const id = nextId;
    setToasts((list) => [...list, { id, message, tone }]);
    timers.set(
      id,
      window.setTimeout(() => dismiss(id), toastDuration)
    );
  };

  return (
    <ToastContext value={{ show }}>
      {props.children}
      <ToastList toasts={toasts()} dismiss={dismiss} />
    </ToastContext>
  );
};

const ToastList = (props: {
  toasts: Array<Toast>;
  dismiss: (id: number) => void;
}) => {
  const { t } = useI18n();
  let container: HTMLElement | undefined;
  createEffect(
    () => props.toasts.at(-1)?.id,
    (latest, previous) => {
      if (previous !== undefined) container?.hidePopover?.();
      if (latest !== undefined) container?.showPopover?.();
    }
  );

  return (
    <section
      ref={container}
      popover="manual"
      class="toast toast-end z-50 m-0 w-full max-w-sm overflow-visible border-0 bg-transparent p-0 text-inherit"
      aria-label={t('app.notifications')}
      aria-live="polite"
    >
      <For each={props.toasts}>
        {(toast) => (
          <div
            class={[
              'alert flex justify-between gap-2',
              toast.tone === 'success' ? 'alert-success' : 'alert-error',
            ]}
          >
            <span class="min-w-0 wrap-anywhere">
              {typeof toast.message === 'string'
                ? toast.message
                : toast.message()}
            </span>
            <button
              type="button"
              class="btn btn-ghost btn-sm text-current hover:border-transparent hover:bg-current/10 active:bg-current/20"
              onClick={() => props.dismiss(toast.id)}
            >
              {t('app.dismiss')}
            </button>
          </div>
        )}
      </For>
    </section>
  );
};

export const useToast = () => useContext(ToastContext);
