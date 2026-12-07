import {
  createMemo,
  createSignal,
  For,
  onFlush,
  onSettled,
  Show,
} from 'solid-js';
import { list, remove } from '../api/feeds';
import type { Feed } from '../api/types';
import { ConfirmDialog } from '../components/confirm-dialog';
import { AsyncBoundary, EmptyState } from '../components/feedback';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { usePageSignal, useSettings, withAbort } from '../resources';
import { FeedEditor } from './feed-editor';

type FeedAction =
  | { kind: 'add' }
  | { kind: 'edit'; feed: Feed }
  | { kind: 'delete'; feed: Feed };

export const FeedsPage = () => {
  const { t } = useI18n();

  return (
    <section class="@container grid min-w-0 gap-5">
      <h1 class="text-2xl font-semibold tracking-tight">{t('nav.feeds')}</h1>
      <AsyncBoundary>
        <FeedCatalog />
      </AsyncBoundary>
    </section>
  );
};

const FeedCatalog = () => {
  const { t } = useI18n();
  const [active, setActive] = createSignal<FeedAction | null>(null, {
    name: 'feed dialog',
  });
  const [revision, setRevision] = createSignal(0, { name: 'feed revision' });
  const feeds = createMemo(
    () => {
      revision();

      return withAbort(list);
    },
    { name: 'feed list' }
  );
  const settings = useSettings();
  let addButton: HTMLButtonElement | undefined;
  const open = (action: FeedAction, trigger: HTMLButtonElement) => {
    trigger.focus();
    setActive(action);
  };
  const close = () => setActive(null);
  const reload = () => {
    onFlush(close);
    setRevision((value) => value + 1);
    onSettled(() => {
      if (document.activeElement === document.body) addButton?.focus();
    });
  };

  return (
    <>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="text-lg font-semibold">{t('feeds.list')}</h2>
        <button
          ref={addButton}
          type="button"
          aria-haspopup="dialog"
          class="btn btn-primary"
          onClick={(event) => open({ kind: 'add' }, event.currentTarget)}
        >
          {t('feeds.add')}
        </button>
      </div>
      <FeedList
        feeds={feeds()}
        defaultMaxItems={settings().default_max_items}
        onAction={open}
      />
      <Show when={active()} keyed>
        {(action) => (
          <FeedDialog
            action={action}
            defaultMaxItems={settings().default_max_items}
            onClose={close}
            onChanged={reload}
          />
        )}
      </Show>
    </>
  );
};

const FeedList = (props: {
  feeds: Array<Feed>;
  defaultMaxItems: number;
  onAction: (action: FeedAction, trigger: HTMLButtonElement) => void;
}) => {
  const { t } = useI18n();

  return (
    <Show
      when={props.feeds.length}
      fallback={
        <div class="rounded-box border border-base-300 bg-base-100">
          <EmptyState title={t('feeds.empty')} />
        </div>
      }
    >
      <ul class="grid min-w-0 gap-3" aria-label={t('feeds.list')}>
        <For each={props.feeds} keyed={(feed) => feed.id}>
          {(feed) => (
            <FeedRow
              feed={feed()}
              defaultMaxItems={props.defaultMaxItems}
              onAction={props.onAction}
            />
          )}
        </For>
      </ul>
    </Show>
  );
};

const FeedRow = (props: {
  feed: Feed;
  defaultMaxItems: number;
  onAction: (action: FeedAction, trigger: HTMLButtonElement) => void;
}) => {
  const { t, locale } = useI18n();
  const count = () =>
    (props.feed.max_items ?? props.defaultMaxItems).toLocaleString(locale());

  return (
    <li class="grid min-w-0 gap-4 rounded-box border border-base-300 bg-base-100 p-4 @2xl:grid-cols-[minmax(0,1fr)_auto] @2xl:items-start">
      <div class="grid min-w-0 gap-1">
        <h3 class="wrap-anywhere font-semibold">{props.feed.name}</h3>
        <p class="wrap-anywhere text-sm text-base-content/70">
          {props.feed.url}
        </p>
        <p class="mt-2 text-sm">
          {props.feed.max_items === null
            ? t('fields.globalValue', {
                value: count(),
                unit: t('settings.unit.items'),
              })
            : t('feeds.itemCount', { count: count() })}
        </p>
        <UsedBy scripts={props.feed.used_by} />
      </div>
      <FeedActions feed={props.feed} onAction={props.onAction} />
    </li>
  );
};

const FeedActions = (
  props: Pick<Parameters<typeof FeedRow>[0], 'feed' | 'onAction'>
) => {
  const { t } = useI18n();

  return (
    <div class="flex flex-wrap items-center gap-2">
      <button
        type="button"
        class="btn btn-sm"
        aria-haspopup="dialog"
        aria-label={t('feeds.editNamed', { name: props.feed.name })}
        onClick={(event) =>
          props.onAction(
            { kind: 'edit', feed: props.feed },
            event.currentTarget
          )
        }
      >
        {t('feeds.edit')}
      </button>
      <button
        type="button"
        class="btn btn-error btn-soft btn-sm"
        aria-haspopup="dialog"
        aria-label={t('feeds.deleteNamed', { name: props.feed.name })}
        onClick={(event) =>
          props.onAction(
            { kind: 'delete', feed: props.feed },
            event.currentTarget
          )
        }
      >
        {t('feeds.delete')}
      </button>
    </div>
  );
};

const UsedBy = (props: { scripts: Feed['used_by']; plainText?: boolean }) => {
  const { t } = useI18n();

  return (
    <Show
      when={props.scripts.length}
      fallback={<p class="text-sm text-base-content/70">{t('feeds.unused')}</p>}
    >
      <div class="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-1 text-sm">
        <span class="text-base-content/70">{t('feeds.usedBy')}</span>
        <ul
          class="flex min-w-0 flex-wrap gap-x-3 gap-y-1"
          aria-label={t('feeds.usedBy')}
        >
          <For each={props.scripts}>
            {(script) => (
              <li class="min-w-0">
                <Show
                  when={!props.plainText}
                  fallback={<span class="wrap-anywhere">{script.name}</span>}
                >
                  <a
                    class="link link-primary wrap-anywhere"
                    href={`/scripts/${encodeURIComponent(script.id)}`}
                  >
                    {script.name}
                  </a>
                </Show>
              </li>
            )}
          </For>
        </ul>
      </div>
    </Show>
  );
};

const FeedDialog = (props: {
  action: FeedAction;
  defaultMaxItems: number;
  onClose: () => void;
  onChanged: () => void;
}) => (
  <Show
    when={props.action.kind === 'delete' && props.action.feed}
    fallback={
      <FeedEditor
        feed={props.action.kind === 'edit' ? props.action.feed : undefined}
        defaultMaxItems={props.defaultMaxItems}
        onClose={props.onClose}
        onSaved={props.onChanged}
      />
    }
  >
    {(feed) => (
      <DeleteFeed
        feed={feed()}
        onClose={props.onClose}
        onRemoved={props.onChanged}
      />
    )}
  </Show>
);

const useDeleteFeed = (props: { feed: Feed; onRemoved: () => void }) => {
  const { t } = useI18n();
  const { show } = useToast();
  const signal = usePageSignal();
  const [pending, setPending] = createSignal(false, { name: 'deleting feed' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'delete feed error',
  });
  const confirm = async () => {
    if (pending()) return;

    setPending(true);
    setError(null);
    try {
      await remove(props.feed.id, signal);
      signal.throwIfAborted();
      show(() => t('feeds.deleted'));
      props.onRemoved();
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      if (!signal.aborted) setPending(false);
    }
  };

  return { pending, error, confirm };
};

const DeleteFeed = (props: {
  feed: Feed;
  onClose: () => void;
  onRemoved: () => void;
}) => {
  const { t } = useI18n();
  const deletion = useDeleteFeed(props);

  return (
    <ConfirmDialog
      open
      title={t('feeds.deleteTitle', { name: props.feed.name })}
      message={t('feeds.deleteNote')}
      confirmLabel={t('feeds.delete')}
      pending={deletion.pending()}
      error={deletion.error()}
      onConfirm={() => void deletion.confirm()}
      onClose={props.onClose}
    >
      <UsedBy scripts={props.feed.used_by} plainText={deletion.pending()} />
    </ConfirmDialog>
  );
};
