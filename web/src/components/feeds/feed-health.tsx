import { Show } from 'solid-js';
import type { Feed } from '../../api/types';
import { type FeedHealth, feedHealth } from '../../format';
import { useI18n } from '../../i18n';

const healthClasses: Record<FeedHealth, string> = {
  healthy: 'badge-success',
  error: 'badge-error',
  warning: 'badge-warning',
  pending: 'badge-ghost',
};

const dotClasses: Record<FeedHealth, string> = {
  healthy: 'status-success',
  error: 'status-error',
  warning: 'status-warning',
  pending: 'status-neutral',
};

const HealthBadge = (props: { feed: Feed }) => {
  const { t } = useI18n();
  const health = () => feedHealth(props.feed);

  return (
    <span
      class={[
        'badge badge-soft gap-1.5 whitespace-nowrap',
        healthClasses[health()],
      ]}
    >
      <span class={['status', dotClasses[health()]]} aria-hidden="true" />
      {t(`feeds.health.${health()}`)}
    </span>
  );
};

/** Health plus the failed-item marker, which a fetch error must not hide. */
export const FeedBadges = (props: { feed: Feed }) => {
  const { t } = useI18n();

  return (
    <span class="flex flex-wrap items-center justify-end gap-1.5">
      <HealthBadge feed={props.feed} />
      <Show when={props.feed.has_failed && feedHealth(props.feed) === 'error'}>
        <span class="badge badge-soft badge-warning whitespace-nowrap">
          {t('feeds.health.warning')}
        </span>
      </Show>
    </span>
  );
};
