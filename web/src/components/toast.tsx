import {
  createContext,
  createSignal,
  For,
  onCleanup,
  type ParentProps,
  useContext,
} from 'solid-js';
import { useI18n } from '../i18n';
import { Icon } from './icons';

type Tone = 'success' | 'error';

type Toast = { id: number; message: string; tone: Tone };

type Toaster = { show: (message: string, tone?: Tone) => void };

const ToastContext = createContext<Toaster>();

const toastDuration = 4000;

export const ToastProvider = (props: ParentProps) => {
  const [toasts, setToasts] = createSignal<Array<Toast>>([], {
    name: 'toasts',
  });
  const timers = new Set<number>();
  let nextId = 0;
  onCleanup(() => {
    for (const timer of timers) window.clearTimeout(timer);
  });
  const dismiss = (id: number) =>
    setToasts((list) => list.filter((toast) => toast.id !== id));
  const show = (message: string, tone: Tone = 'success') => {
    nextId += 1;
    const id = nextId;
    setToasts((list) => [...list, { id, message, tone }]);
    const timer = window.setTimeout(() => {
      timers.delete(timer);
      dismiss(id);
    }, toastDuration);
    timers.add(timer);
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

  return (
    <section
      class="toast toast-end toast-bottom z-50"
      aria-label={t('app.notifications')}
      aria-live="polite"
    >
      <For each={props.toasts}>
        {(toast) => (
          <div
            role="status"
            class={[
              'alert shadow-lg',
              toast.tone === 'success' ? 'alert-success' : 'alert-error',
            ]}
          >
            <Icon name={toast.tone === 'success' ? 'check' : 'alert'} />
            <span>{toast.message}</span>
            <button
              type="button"
              class="btn btn-ghost btn-xs"
              aria-label={t('app.dismiss')}
              onClick={() => props.dismiss(toast.id)}
            >
              ×
            </button>
          </div>
        )}
      </For>
    </section>
  );
};

export const useToast = () => useContext(ToastContext);
