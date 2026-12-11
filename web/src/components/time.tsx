import type { JSX } from '@solidjs/web';
import {
  createContext,
  createSignal,
  onSettled,
  Show,
  useContext,
} from 'solid-js';
import { formatDateTime, formatRelative } from '../format';
import { useI18n } from '../i18n';

export const RelativeTime = (props: { value: number | null }) => (
  <Show when={props.value !== null} fallback={<Never />}>
    <Timestamp value={props.value ?? 0} />
  </Show>
);

const Never = () => {
  const { t } = useI18n();

  return <>{t('time.never')}</>;
};

const createClock = () => {
  const [now, setNow] = createSignal(Date.now(), { name: 'relative time now' });
  onSettled(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 30_000);

    return () => window.clearInterval(timer);
  });

  return now;
};

const ClockContext = createContext(createClock);

export const ClockProvider = (props: { children: JSX.Element }) => {
  const now = createClock();

  return <ClockContext value={() => now}>{props.children}</ClockContext>;
};

export const useNow = () => useContext(ClockContext)();

const Timestamp = (props: { value: number }) => {
  const { locale } = useI18n();
  const now = useNow();

  return (
    <time
      datetime={new Date(props.value).toISOString()}
      title={formatDateTime(props.value, locale())}
    >
      {formatRelative(props.value, now(), locale())}
    </time>
  );
};
