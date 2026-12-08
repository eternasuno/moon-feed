import { createSignal, onSettled, Show } from 'solid-js';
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

const Timestamp = (props: { value: number }) => {
  const { locale } = useI18n();
  const [now, setNow] = createSignal(Date.now(), { name: 'relative time now' });
  onSettled(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 30_000);

    return () => window.clearInterval(timer);
  });

  return (
    <time
      datetime={new Date(props.value).toISOString()}
      title={formatDateTime(props.value, locale())}
    >
      {formatRelative(props.value, now(), locale())}
    </time>
  );
};
