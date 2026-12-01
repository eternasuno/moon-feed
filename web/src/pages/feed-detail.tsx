import { useParams } from '@solidjs/router';
import {
  createContext,
  createMemo,
  createSignal,
  For,
  type ParentProps,
  Show,
  useContext,
} from 'solid-js';
import { getFeed } from '../api/feeds';
import type { Feed } from '../api/types';
import { AsyncBoundary, CopyButton } from '../components/feedback';
import { feedPath } from '../components/feeds/feed-card';
import { FeedBadges } from '../components/feeds/feed-health';
import { Icon } from '../components/icons';
import { Breadcrumbs } from '../components/page-header';
import { RelativeTime } from '../components/time';
import { useI18n } from '../i18n';
import { withAbort } from '../resources';

type FeedContextValue = {
  feed: () => Feed;
  setFeed: (feed: Feed) => void;
};

const FeedContext = createContext<FeedContextValue>();

export const useFeed = () => useContext(FeedContext);

export const FeedDetail = (props: ParentProps) => {
  const params = useParams<{ id: string }>();

  return (
    <AsyncBoundary on={params.id}>
      <Show when={params.id} keyed>
        {(id) => <LoadedFeed id={id}>{props.children}</LoadedFeed>}
      </Show>
    </AsyncBoundary>
  );
};

const LoadedFeed = (props: ParentProps<{ id: string }>) => {
  const loaded = createMemo(
    () => withAbort((signal) => getFeed(props.id, signal)),
    { name: 'feed' }
  );
  const [saved, setSaved] = createSignal<Feed>();
  const feed = () => saved() ?? loaded();

  return (
    <FeedContext value={{ feed, setFeed: setSaved }}>
      <section class="grid gap-6">
        <FeedHeader feed={feed()} />
        <FeedTabs id={props.id} />
        <div>{props.children}</div>
      </section>
    </FeedContext>
  );
};

const FeedHeader = (props: { feed: Feed }) => {
  const { t } = useI18n();

  return (
    <header class="grid gap-5">
      <div>
        <Breadcrumbs current={props.feed.name} />
        <div class="flex flex-wrap items-center gap-3">
          <h1 class="text-3xl font-semibold tracking-tight wrap-anywhere">
            {props.feed.name}
          </h1>
          <FeedBadges feed={props.feed} />
        </div>
        <a
          class="link link-hover mt-1 inline-block text-sm text-base-content/60 wrap-anywhere"
          href={props.feed.source.value}
          target="_blank"
          rel="noopener noreferrer"
        >
          {props.feed.source.value}
        </a>
      </div>
      <OutputUrl url={props.feed.feed_url} />
      <FeedMeta feed={props.feed} />
      <Show when={props.feed.state.last_error}>
        {(error) => (
          <div role="alert" class="alert alert-error alert-soft items-start">
            <Icon name="alert" class="mt-0.5 size-5 shrink-0" />
            <div class="min-w-0">
              <p class="font-medium">{t('feeds.lastError')}</p>
              <p class="text-sm wrap-anywhere">{error()}</p>
            </div>
          </div>
        )}
      </Show>
    </header>
  );
};

const OutputUrl = (props: { url: string }) => {
  const { t } = useI18n();

  return (
    <div class="grid gap-1.5">
      <span class="text-sm font-medium" id="output-url-label">
        {t('feeds.outputUrl')}
      </span>
      <div class="join w-full">
        <input
          class="input join-item w-full font-mono text-sm"
          readonly
          value={props.url}
          aria-labelledby="output-url-label"
          onFocus={(event) => event.currentTarget.select()}
        />
        <CopyButton
          text={props.url}
          label={t('feeds.copyUrl')}
          class="btn join-item"
        />
        <a
          class="btn join-item"
          href={props.url}
          target="_blank"
          rel="noopener noreferrer"
          title={t('feeds.openUrl')}
          aria-label={t('feeds.openUrl')}
        >
          <Icon name="external" />
        </a>
      </div>
    </div>
  );
};

const FeedMeta = (props: { feed: Feed }) => {
  const { t } = useI18n();

  return (
    <dl class="grid grid-cols-2 gap-px overflow-hidden rounded-box border border-base-300 bg-base-300 text-sm sm:grid-cols-4">
      <MetaItem label={t('feeds.lastFetch')}>
        <RelativeTime value={props.feed.state.last_fetch_at} />
      </MetaItem>
      <MetaItem label={t('feeds.lastSuccess')}>
        <RelativeTime value={props.feed.state.last_success_at} />
      </MetaItem>
      <MetaItem label={t('feeds.nextFetch')}>
        <RelativeTime value={props.feed.state.next_fetch_at} />
      </MetaItem>
      <MetaItem label={t('feeds.processing')}>{props.feed.processing}</MetaItem>
    </dl>
  );
};

const MetaItem = (props: ParentProps<{ label: string }>) => (
  <div class="bg-base-100 px-4 py-3">
    <dt class="text-xs text-base-content/60">{props.label}</dt>
    <dd class="mt-0.5 font-medium">{props.children}</dd>
  </div>
);

const tabs = [
  { path: '', label: 'feeds.tab.items', icon: 'list' },
  { path: '/script', label: 'feeds.tab.script', icon: 'code' },
  { path: '/settings', label: 'feeds.tab.settings', icon: 'settings' },
] as const;

const FeedTabs = (props: { id: string }) => {
  const { t } = useI18n();

  return (
    <nav
      class="tabs tabs-border overflow-x-auto border-b border-base-300"
      aria-label={t('feeds.tabs')}
    >
      <For each={tabs}>
        {(tab) => (
          <a
            class="tab gap-2 aria-[current=page]:tab-active"
            href={`${feedPath(props.id)}${tab.path}`}
          >
            <Icon name={tab.icon} />
            {t(tab.label)}
          </a>
        )}
      </For>
    </nav>
  );
};
