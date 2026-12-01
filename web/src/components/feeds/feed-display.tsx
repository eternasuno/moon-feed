import { createMemo, createSignal, Show } from 'solid-js';
import { useI18n } from '../../i18n';
import type { Feed } from '../../types';

export const FeedDate = (props: { value: number | null }) => {
  const { locale, t } = useI18n();
  const formatter = createMemo(
    () =>
      new Intl.DateTimeFormat(locale(), {
        dateStyle: 'medium',
        timeStyle: 'short',
      })
  );

  return (
    <Show
      when={props.value !== null ? new Date(props.value) : null}
      fallback={t('feeds.none')}
    >
      {(date) => (
        <time datetime={date().toISOString()}>
          {formatter().format(date())}
        </time>
      )}
    </Show>
  );
};

export const CopyFeedUrl = (props: { url: string }) => {
  const { t } = useI18n();
  const [result, setResult] = createSignal<'copied' | 'error'>();
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(props.url);
      setResult('copied');
    } catch {
      setResult('error');
    }
  };

  return (
    <div class="flex flex-wrap items-center gap-2">
      <button class="btn btn-sm" type="button" onClick={() => void copy()}>
        {t('feeds.copy')}
      </button>
      <span
        role="status"
        class={['text-sm', { 'text-error': result() === 'error' }]}
      >
        <Show when={result()}>
          {(status) =>
            t(status() === 'copied' ? 'feeds.copied' : 'feeds.copyError')
          }
        </Show>
      </span>
    </div>
  );
};

export const FeedSummary = (props: { feed: Feed }) => {
  const { t } = useI18n();

  return (
    <section class="grid gap-4 rounded-box border border-base-300 bg-base-100 p-4 sm:p-6">
      <div class="flex flex-wrap items-end justify-between gap-3">
        <div class="min-w-0">
          <p class="text-sm font-medium">{t('feeds.feedUrl')}</p>
          <a
            class="link wrap-anywhere"
            href={props.feed.feed_url}
            target="_blank"
            rel="noopener noreferrer"
          >
            {props.feed.feed_url}
          </a>
        </div>
        <CopyFeedUrl url={props.feed.feed_url} />
      </div>
      <dl class="flex flex-wrap gap-x-8 gap-y-3 border-t border-base-300 pt-4 text-sm">
        <div>
          <dt class="font-medium">{t('feeds.lastFetch')}</dt>
          <dd>
            <FeedDate value={props.feed.state.last_fetch_at} />
          </dd>
        </div>
        <div>
          <dt class="font-medium">{t('feeds.lastSuccess')}</dt>
          <dd>
            <FeedDate value={props.feed.state.last_success_at} />
          </dd>
        </div>
        <div class="min-w-0">
          <dt class="font-medium">{t('feeds.lastError')}</dt>
          <dd class="wrap-anywhere">
            {props.feed.state.last_error ?? t('feeds.none')}
          </dd>
        </div>
      </dl>
    </section>
  );
};
