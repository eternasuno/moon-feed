import { createMemo, createSignal, For, Show } from 'solid-js';
import { getFeeds } from '../api/feeds';
import type { Feed } from '../api/types';
import { AsyncBoundary, EmptyState } from '../components/feedback';
import { FeedCard } from '../components/feeds/feed-card';
import { Icon } from '../components/icons';
import { PageHeader } from '../components/page-header';
import { feedHealth, needsAttention } from '../format';
import { useI18n } from '../i18n';
import { withAbort } from '../resources';

const NewFeedLink = () => {
  const { t } = useI18n();

  return (
    <a class="btn btn-primary" href="/feeds/new">
      <Icon name="plus" />
      {t('feeds.new')}
    </a>
  );
};

export const FeedList = () => {
  const { t } = useI18n();

  return (
    <section>
      <PageHeader
        title={t('feeds.title')}
        subtitle={t('feeds.subtitle')}
        action={<NewFeedLink />}
      />
      <AsyncBoundary>
        <LoadedFeeds />
      </AsyncBoundary>
    </section>
  );
};

const LoadedFeeds = () => {
  const { t } = useI18n();
  const feeds = createMemo(() => withAbort(getFeeds), { name: 'feeds' });

  return (
    <Show
      when={feeds()?.length}
      fallback={
        <EmptyState
          icon="rss"
          title={t('feeds.empty.title')}
          body={t('feeds.empty.body')}
        >
          <NewFeedLink />
        </EmptyState>
      }
    >
      <FeedStats feeds={feeds()} />
      <FilteredFeeds feeds={feeds()} />
    </Show>
  );
};

const FeedStats = (props: { feeds: Array<Feed> }) => {
  const { t } = useI18n();
  const count = (predicate: (feed: Feed) => boolean) =>
    props.feeds.filter(predicate).length;

  return (
    <dl class="stats mb-6 grid w-full grid-flow-row grid-cols-2 border border-base-300 bg-base-100 lg:grid-cols-4">
      <Stat label={t('feeds.stats.total')} value={props.feeds.length} />
      <Stat
        label={t('feeds.stats.healthy')}
        value={count((feed) => feedHealth(feed) === 'healthy')}
        class="text-success"
      />
      <Stat
        label={t('feeds.stats.attention')}
        value={count(needsAttention)}
        class="text-warning"
      />
      <Stat
        label={t('feeds.stats.processing')}
        value={props.feeds.reduce((sum, feed) => sum + feed.processing, 0)}
        class="text-info"
      />
    </dl>
  );
};

const Stat = (props: { label: string; value: number; class?: string }) => (
  <div class="stat">
    <dt class="stat-title">{props.label}</dt>
    <dd class={['stat-value text-3xl', props.class]}>{props.value}</dd>
  </div>
);

type Filter = 'all' | 'attention';

const matches = (feed: Feed, query: string, filter: Filter) => {
  if (filter === 'attention' && !needsAttention(feed)) return false;

  const needle = query.trim().toLowerCase();

  return (
    feed.name.toLowerCase().includes(needle) ||
    feed.source.value.toLowerCase().includes(needle)
  );
};

const FilteredFeeds = (props: { feeds: Array<Feed> }) => {
  const { t } = useI18n();
  const [query, setQuery] = createSignal('', { name: 'feed search' });
  const [filter, setFilter] = createSignal<Filter>('all', {
    name: 'feed filter',
  });
  const visible = createMemo(() =>
    props.feeds.filter((feed) => matches(feed, query(), filter()))
  );

  return (
    <>
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <label class="input w-full sm:w-80">
          <Icon name="search" class="size-4 opacity-60" />
          <input
            type="search"
            placeholder={t('feeds.search')}
            aria-label={t('feeds.search')}
            onInput={(event) => setQuery(event.currentTarget.value)}
          />
        </label>
        <FilterTabs value={filter()} onChange={setFilter} />
      </div>
      <Show
        when={visible().length}
        fallback={
          <p class="rounded-box bg-base-100 p-6 text-center text-base-content/70">
            {t('feeds.noMatches')}
          </p>
        }
      >
        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          <For each={visible()} keyed={(feed) => feed.id}>
            {(feed) => <FeedCard feed={feed()} />}
          </For>
        </div>
      </Show>
    </>
  );
};

const FilterTabs = (props: {
  value: Filter;
  onChange: (filter: Filter) => void;
}) => {
  const { t } = useI18n();

  return (
    <fieldset class="join">
      <legend class="sr-only">{t('feeds.filter')}</legend>
      <For each={['all', 'attention'] as const}>
        {(option) => (
          <button
            type="button"
            class={[
              'btn join-item btn-sm',
              props.value === option ? 'btn-primary' : 'btn-ghost',
            ]}
            aria-pressed={props.value === option ? 'true' : 'false'}
            onClick={() => props.onChange(option)}
          >
            {t(`feeds.filter.${option}`)}
          </button>
        )}
      </For>
    </fieldset>
  );
};
