import { useNavigate, useParams } from '@solidjs/router';
import {
  createMemo,
  createSignal,
  Errored,
  Loading,
  onCleanup,
  Show,
} from 'solid-js';
import { getSettings } from '../api';
import { DeleteFeed } from '../components/feeds/delete-feed';
import { FeedSummary } from '../components/feeds/feed-display';
import { FeedForm } from '../components/feeds/feed-form';
import { FeedItems } from '../components/feeds/feed-items';
import { FeedTabs } from '../components/feeds/feed-tabs';
import { LoadError, LoadingStatus } from '../components/layout';
import { ScriptTab } from '../components/script/script-tab';
import { createFeed, getFeed, updateFeed } from '../feeds-api';
import { useI18n } from '../i18n';
import type { Feed, FeedInput } from '../types';

const emptyFeed: FeedInput = {
  name: '',
  source: { kind: 'rss_url', value: '' },
  channel: { title: '', description: '', link: '', language: '', image: '' },
  options: { fetch_interval_min: null, max_items: null },
};

export const FeedEdit = () => {
  const params = useParams<{ id?: string }>();
  const { t } = useI18n();

  return (
    <section class="grid gap-5">
      <a class="link link-hover justify-self-start" href="/">
        {t('feeds.back')}
      </a>
      <Errored
        fallback={(error, reset) => <LoadError error={error()} retry={reset} />}
      >
        <Loading on={params.id} fallback={<LoadingStatus />}>
          <Show when={params.id} keyed fallback={<NewFeed />}>
            {(id) => <LoadedFeed id={id} />}
          </Show>
        </Loading>
      </Errored>
    </section>
  );
};

const NewFeed = () => {
  const { t } = useI18n();
  const navigate = useNavigate();
  const settings = createMemo(() => {
    const controller = new AbortController();
    onCleanup(() => controller.abort());

    return getSettings(controller.signal);
  });

  return (
    <div class="grid gap-5">
      <h1 class="text-3xl font-semibold tracking-tight">{t('feeds.new')}</h1>
      <div class="rounded-box border border-base-300 bg-base-100 p-4 sm:p-6">
        <FeedForm
          initial={emptyFeed}
          settings={settings()}
          save={createFeed}
          onSaved={(feed) =>
            navigate(`/feeds/${encodeURIComponent(feed.id)}`, { replace: true })
          }
        />
      </div>
    </div>
  );
};

const LoadedFeed = (props: { id: string }) => {
  const initial = createMemo(() => {
    const controller = new AbortController();
    onCleanup(() => controller.abort());

    return getFeed(props.id, controller.signal);
  });
  const [saved, setSaved] = createSignal<Feed>();
  const feed = () => saved() ?? initial();

  return (
    <div class="grid gap-5">
      <h1 class="wrap-anywhere text-3xl font-semibold tracking-tight">
        {feed().name}
      </h1>
      <FeedSummary feed={feed()} />
      <FeedTabs
        settings={<FeedSettings feed={feed()} onSaved={setSaved} />}
        items={<FeedItems feedId={props.id} />}
        script={<ScriptTab feedId={props.id} />}
      />
    </div>
  );
};

const FeedSettings = (props: { feed: Feed; onSaved: (feed: Feed) => void }) => {
  const settings = createMemo(() => {
    const controller = new AbortController();
    onCleanup(() => controller.abort());

    return getSettings(controller.signal);
  });

  return (
    <div class="grid gap-6 rounded-box border border-base-300 bg-base-100 p-4 sm:p-6">
      <FeedForm
        initial={props.feed}
        settings={settings()}
        save={(input, signal) => updateFeed(props.feed.id, input, signal)}
        onSaved={props.onSaved}
      />
      <DeleteFeed feed={props.feed} />
    </div>
  );
};
