import { Show } from 'solid-js';
import type { Feed } from '../../api/types';
import { sourceHost } from '../../format';
import { useI18n } from '../../i18n';
import { CopyButton } from '../feedback';
import { Icon } from '../icons';
import { RelativeTime } from '../time';
import { FeedBadges } from './feed-health';

export const feedPath = (id: string) => `/feeds/${encodeURIComponent(id)}`;

export const FeedCard = (props: { feed: Feed }) => {
  const { t } = useI18n();

  return (
    <article class="card relative border border-base-300 bg-base-100 transition hover:border-primary/40 hover:shadow-md">
      <div class="card-body gap-4 p-5">
        <header class="flex items-start justify-between gap-3">
          <div class="min-w-0">
            <h2 class="card-title text-base wrap-anywhere">
              <a
                class="after:absolute after:inset-0 focus-visible:outline-none"
                href={feedPath(props.feed.id)}
              >
                {props.feed.name}
              </a>
            </h2>
            <p class="truncate text-sm text-base-content/60">
              {sourceHost(props.feed.source.value)}
            </p>
          </div>
          <FeedBadges feed={props.feed} />
        </header>
        <Show when={props.feed.state.last_error}>
          {(error) => (
            <p class="line-clamp-2 rounded-field bg-error/10 px-3 py-2 text-xs text-error wrap-anywhere">
              {error()}
            </p>
          )}
        </Show>
        <footer class="flex items-center justify-between gap-3 text-sm text-base-content/70">
          <span class="flex items-center gap-1.5">
            <Icon name="clock" />
            <span class="sr-only">{t('feeds.lastSuccess')}</span>
            <RelativeTime value={props.feed.state.last_success_at} />
          </span>
          <span class="relative z-10 flex items-center gap-2">
            <span
              class={[
                'badge badge-soft badge-sm',
                props.feed.processing > 0 ? 'badge-info' : 'badge-ghost',
              ]}
            >
              {t('feeds.processingCount', { count: props.feed.processing })}
            </span>
            <CopyButton text={props.feed.feed_url} label={t('feeds.copyUrl')} />
          </span>
        </footer>
      </div>
    </article>
  );
};
