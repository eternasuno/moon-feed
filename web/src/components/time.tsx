import { createSignal, onSettled, Show } from 'solid-js';
import { formatDateTime, formatRelative } from '../format';
import { useI18n } from '../i18n';

const tickMs = 30_000;

export const RelativeTime = (props: { value: number | null }) => {
  const { locale, t } = useI18n();
  const [now, setNow] = createSignal(Date.now(), { name: 'relative time now' });
  const value = () => props.value ?? 0;
  onSettled(() => {
    const timer = window.setInterval(() => setNow(Date.now()), tickMs);

    return () => window.clearInterval(timer);
  });

  return (
    <Show when={props.value !== null} fallback={t('time.never')}>
      <time
        datetime={new Date(value()).toISOString()}
        title={formatDateTime(value(), locale())}
      >
        {formatRelative(value(), now(), locale())}
      </time>
    </Show>
  );
};
