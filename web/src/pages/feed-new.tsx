import { useNavigate } from '@solidjs/router';
import { createFeed } from '../api/feeds';
import type { FeedInput } from '../api/types';
import { AsyncBoundary } from '../components/feedback';
import { feedPath } from '../components/feeds/feed-card';
import { FeedForm } from '../components/feeds/feed-form';
import { Breadcrumbs, PageHeader } from '../components/page-header';
import { useI18n } from '../i18n';
import { useSettings } from '../resources';

const emptyFeed: FeedInput = {
  name: '',
  source: { kind: 'rss_url', value: '' },
  channel: { title: '', description: '', link: '', language: '', image: '' },
  options: { fetch_interval_min: null, max_items: null },
};

export const FeedNew = () => {
  const { t } = useI18n();

  return (
    <section class="mx-auto max-w-4xl">
      <Breadcrumbs current={t('feeds.new')} />
      <PageHeader title={t('feeds.new')} />
      <AsyncBoundary>
        <NewFeedForm />
      </AsyncBoundary>
    </section>
  );
};

const NewFeedForm = () => {
  const navigate = useNavigate();
  const settings = useSettings();

  return (
    <FeedForm
      mode="create"
      initial={emptyFeed}
      settings={settings()}
      save={createFeed}
      onSaved={(feed) => navigate(feedPath(feed.id), { replace: true })}
    />
  );
};
