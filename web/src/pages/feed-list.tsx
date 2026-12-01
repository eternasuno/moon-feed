import { createMemo, Errored, For, Loading, onCleanup, Show } from 'solid-js';
import { CopyFeedUrl, FeedDate } from '../components/feeds/feed-display';
import { LoadError, LoadingStatus } from '../components/layout';
import { getFeeds } from '../feeds-api';
import { useI18n } from '../i18n';
import type { Feed } from '../types';

export const FeedList = () => {
  const { t } = useI18n();

  return (
    <section class="grid gap-6">
      <header class="flex flex-wrap items-center justify-between gap-4">
        <h1 class="text-3xl font-semibold tracking-tight">{t('feeds.list')}</h1>
        <a class="btn btn-primary" href="/feeds/new">
          {t('feeds.new')}
        </a>
      </header>
      <Errored
        fallback={(error, reset) => <LoadError error={error()} retry={reset} />}
      >
        <Loading fallback={<LoadingStatus />}>
          <LoadedFeeds />
        </Loading>
      </Errored>
    </section>
  );
};

const LoadedFeeds = () => {
  const { t } = useI18n();
  const feeds = createMemo(() => {
    const controller = new AbortController();
    onCleanup(() => controller.abort());

    return getFeeds(controller.signal);
  });

  return (
    <Show
      when={feeds()?.length}
      fallback={<p class="rounded-box bg-base-100 p-6">{t('feeds.empty')}</p>}
    >
      <div class="overflow-x-auto rounded-box border border-base-300 bg-base-100">
        <table class="table">
          <thead>
            <tr>
              <th scope="col">{t('feeds.name')}</th>
              <th scope="col">{t('feeds.status')}</th>
              <th scope="col">{t('feeds.lastSuccess')}</th>
              <th scope="col">{t('feeds.actions')}</th>
            </tr>
          </thead>
          <tbody>
            <For each={feeds()}>{(feed) => <FeedRow feed={feed} />}</For>
          </tbody>
        </table>
      </div>
    </Show>
  );
};

const FeedRow = (props: { feed: Feed }) => {
  const { t } = useI18n();
  const editUrl = () => `/feeds/${encodeURIComponent(props.feed.id)}`;

  return (
    <tr>
      <th scope="row" class="min-w-40">
        <a class="link link-hover wrap-anywhere" href={editUrl()}>
          {props.feed.name}
        </a>
        <p class="mt-1 wrap-anywhere text-xs font-normal text-base-content/70">
          {props.feed.source.value}
        </p>
      </th>
      <td>
        <FeedStatus feed={props.feed} />
      </td>
      <td>
        <FeedDate value={props.feed.state.last_success_at} />
      </td>
      <td>
        <div class="flex flex-wrap items-center gap-2">
          <a class="btn btn-sm btn-ghost" href={editUrl()}>
            {t('feeds.edit')}
          </a>
          <CopyFeedUrl url={props.feed.feed_url} />
        </div>
      </td>
    </tr>
  );
};

const FeedStatus = (props: { feed: Feed }) => {
  const { t } = useI18n();

  return (
    <div class="flex flex-col items-start gap-1.5">
      <Show when={props.feed.state.last_error}>
        {(error) => (
          <span class="badge badge-error" title={error()}>
            {t('feeds.fetchError')}
          </span>
        )}
      </Show>
      <Show when={props.feed.has_failed}>
        <span class="badge badge-warning">{t('feeds.failedItems')}</span>
      </Show>
      <span class="badge badge-ghost">
        {t('feeds.processingCount', { count: props.feed.processing })}
      </span>
    </div>
  );
};
