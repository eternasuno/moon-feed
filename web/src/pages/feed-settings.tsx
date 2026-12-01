import { useNavigate } from '@solidjs/router';
import { createSignal, onCleanup } from 'solid-js';
import { deleteFeed, updateFeed } from '../api/feeds';
import type { Feed } from '../api/types';
import { ConfirmDialog } from '../components/confirm-dialog';
import { AsyncBoundary } from '../components/feedback';
import { FeedForm } from '../components/feeds/feed-form';
import { Icon } from '../components/icons';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { useSettings } from '../resources';
import { useFeed } from './feed-detail';

export const FeedSettingsPage = () => (
  <AsyncBoundary>
    <EditFeed />
  </AsyncBoundary>
);

const EditFeed = () => {
  const { feed, setFeed } = useFeed();
  const settings = useSettings();

  return (
    <div class="grid gap-8">
      <FeedForm
        mode="edit"
        initial={feed()}
        settings={settings()}
        save={(input, signal) => updateFeed(feed().id, input, signal)}
        onSaved={setFeed}
      />
      <DangerZone feed={feed()} />
    </div>
  );
};

const DangerZone = (props: { feed: Feed }) => {
  const { t } = useI18n();
  const navigate = useNavigate();
  const toast = useToast();
  const [open, setOpen] = createSignal(false, { name: 'delete dialog open' });
  const [pending, setPending] = createSignal(false, { name: 'deleting feed' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'delete error',
  });
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const remove = async () => {
    setPending(true);
    setError(null);
    try {
      await deleteFeed(props.feed.id, controller.signal);
      toast.show(t('feeds.danger.deleted', { name: props.feed.name }));
      setOpen(false);
      navigate('/', { replace: true });
    } catch (failure) {
      if (!controller.signal.aborted) setError(failure);
    } finally {
      setPending(false);
    }
  };

  return (
    <section class="flex flex-wrap items-center justify-between gap-4 rounded-box border border-error/40 bg-error/5 p-5 sm:p-6">
      <div class="max-w-xl">
        <h2 class="font-semibold text-error">{t('feeds.danger.title')}</h2>
        <p class="mt-1 text-sm text-base-content/70">
          {t('feeds.danger.body')}
        </p>
      </div>
      <button
        type="button"
        class="btn btn-error btn-outline"
        onClick={() => {
          setError(null);
          setOpen(true);
        }}
      >
        <Icon name="trash" />
        {t('feeds.danger.delete')}
      </button>
      <ConfirmDialog
        open={open()}
        title={t('feeds.danger.title')}
        message={t('feeds.danger.confirm', { name: props.feed.name })}
        confirmLabel={t(
          pending() ? 'feeds.danger.deleting' : 'feeds.danger.delete'
        )}
        pending={pending()}
        error={error()}
        onConfirm={() => void remove()}
        onClose={() => setOpen(false)}
      />
    </section>
  );
};
