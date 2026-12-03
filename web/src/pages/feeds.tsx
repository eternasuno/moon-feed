import {
  createMemo,
  createSignal,
  For,
  onCleanup,
  refresh,
  Show,
} from 'solid-js';
import { getSettings } from '../api/client';
import { list, remove } from '../api/feeds';
import type { Feed } from '../api/types';
import { ConfirmDialog } from '../components/confirm-dialog';
import { AsyncBoundary, EmptyState } from '../components/feedback';
import { Icon } from '../components/icons';
import { PageHeader } from '../components/page-header';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { withAbort } from '../resources';
import { FeedEditor } from './feed-editor';

type Editor = { feed?: Feed };

export const FeedsPage = () => {
  const { t } = useI18n();
  const [editor, setEditor] = createSignal<Editor | null>(null, {
    name: 'feed editor',
  });
  const feeds = createMemo(() => withAbort(list), {
    name: 'feeds',
  });
  const settings = createMemo(() => withAbort(getSettings), {
    name: 'feed global settings',
  });
  const reload = () => {
    void refresh(feeds);
  };

  return (
    <section>
      <PageHeader
        title={t('nav.feeds')}
        action={
          <button
            class="btn btn-primary"
            type="button"
            onClick={() => setEditor({})}
          >
            <Icon name="plus" />
            {t('feeds.add')}
          </button>
        }
      />
      <AsyncBoundary>
        <FeedList
          feeds={feeds()}
          defaultMaxItems={settings().default_max_items}
          onEdit={(feed) => setEditor({ feed })}
          onRemoved={reload}
        />
      </AsyncBoundary>
      <Show when={editor()} keyed>
        {(selection) => (
          <AsyncBoundary>
            <FeedEditor
              feed={selection.feed}
              defaultMaxItems={settings().default_max_items}
              onClose={() => setEditor(null)}
              onSaved={reload}
            />
          </AsyncBoundary>
        )}
      </Show>
    </section>
  );
};

const FeedList = (props: {
  feeds: Array<Feed>;
  defaultMaxItems: number;
  onEdit: (feed: Feed) => void;
  onRemoved: () => void;
}) => {
  const { t } = useI18n();
  const [deleting, setDeleting] = createSignal<Feed | null>(null, {
    name: 'feed to delete',
  });

  return (
    <>
      <Show
        when={props.feeds.length}
        fallback={<EmptyState icon="rss" title={t('feeds.empty')} />}
      >
        <ul class="grid gap-3" aria-label={t('nav.feeds')}>
          <For each={props.feeds}>
            {(feed) => (
              <FeedRow
                feed={feed}
                defaultMaxItems={props.defaultMaxItems}
                onEdit={() => props.onEdit(feed)}
                onDelete={() => setDeleting(feed)}
              />
            )}
          </For>
        </ul>
      </Show>
      <Show when={deleting()} keyed>
        {(feed) => (
          <DeleteFeed
            feed={feed}
            onClose={() => setDeleting(null)}
            onRemoved={props.onRemoved}
          />
        )}
      </Show>
    </>
  );
};

const UsedBy = (props: { scripts: Feed['used_by'] }) => {
  const { t } = useI18n();

  return (
    <Show
      when={props.scripts.length}
      fallback={<span class="text-base-content/60">{t('feeds.unused')}</span>}
    >
      <ul class="flex flex-wrap gap-1.5">
        <For each={props.scripts}>
          {(script) => (
            <li>
              <a
                class="badge badge-soft h-auto max-w-full wrap-anywhere hover:badge-primary"
                href={`/scripts/${encodeURIComponent(script.id)}`}
              >
                {script.name}
              </a>
            </li>
          )}
        </For>
      </ul>
    </Show>
  );
};

const MaxItems = (props: { value: number | null; global: number }) => {
  const { t } = useI18n();
  const unit = () => t('settings.unit.items');

  return (
    <Show
      when={props.value !== null}
      fallback={
        <span class="text-base-content/60">
          {t('fields.globalValue', { value: props.global, unit: unit() })}
        </span>
      }
    >
      {props.value} {unit()}
    </Show>
  );
};

const FeedRow = (props: {
  feed: Feed;
  defaultMaxItems: number;
  onEdit: () => void;
  onDelete: () => void;
}) => {
  const { t } = useI18n();

  return (
    <li class="rounded-box border border-base-300 bg-base-100 p-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0 wrap-anywhere">
          <h2 class="font-semibold">{props.feed.name}</h2>
          <p class="text-sm text-base-content/70">{props.feed.url}</p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button
            type="button"
            class="btn btn-sm"
            aria-label={t('feeds.editNamed', {
              name: props.feed.name,
            })}
            onClick={() => props.onEdit()}
          >
            {t('feeds.edit')}
          </button>
          <button
            type="button"
            class="btn btn-error btn-outline btn-sm"
            aria-label={t('feeds.deleteNamed', {
              name: props.feed.name,
            })}
            onClick={() => props.onDelete()}
          >
            {t('feeds.delete')}
          </button>
        </div>
      </div>
      <dl class="mt-3 grid gap-x-4 gap-y-2 border-t border-base-300 pt-3 text-sm sm:grid-cols-[max-content_minmax(0,1fr)]">
        <dt class="text-base-content/70">{t('feeds.maxItems')}</dt>
        <dd>
          <MaxItems
            value={props.feed.max_items}
            global={props.defaultMaxItems}
          />
        </dd>
        <dt class="text-base-content/70">{t('feeds.usedBy')}</dt>
        <dd class="min-w-0">
          <UsedBy scripts={props.feed.used_by} />
        </dd>
      </dl>
    </li>
  );
};

const DeleteFeed = (props: {
  feed: Feed;
  onClose: () => void;
  onRemoved: () => void;
}) => {
  const { t } = useI18n();
  const toast = useToast();
  const [pending, setPending] = createSignal(false, {
    name: 'deleting feed',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'delete feed error',
  });
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const confirm = async () => {
    if (pending()) return;

    setPending(true);
    setError(null);
    try {
      await remove(props.feed.id, controller.signal);
      if (controller.signal.aborted) return;

      props.onClose();
      toast.show(t('feeds.deleted'));
      props.onRemoved();
    } catch (failure) {
      if (!controller.signal.aborted) setError(failure);
    } finally {
      setPending(false);
    }
  };

  return (
    <ConfirmDialog
      open
      title={t('feeds.deleteNamed', { name: props.feed.name })}
      message={t('feeds.deleteNote')}
      confirmLabel={t('feeds.delete')}
      pending={pending()}
      error={error()}
      onConfirm={() => void confirm()}
      onClose={props.onClose}
    >
      <div class="grid gap-1 text-sm">
        <p class="font-medium">{t('feeds.usedBy')}</p>
        <UsedBy scripts={props.feed.used_by} />
      </div>
    </ConfirmDialog>
  );
};
