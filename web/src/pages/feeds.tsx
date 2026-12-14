import { For, Show } from 'solid-js';
import { list, remove } from '../api/feeds';
import type { Feed } from '../api/types';
import {
  CreateButton,
  useCatalog,
  useConfirmedDelete,
} from '../components/catalog';
import { ConfirmDialog } from '../components/confirm-dialog';
import { AsyncBoundary, EmptyState } from '../components/feedback';
import { PageHeader } from '../components/page-header';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { useSettings } from '../resources';
import { FeedEditor } from './feed-editor';

type FeedAction =
  | { kind: 'add' }
  | { kind: 'edit'; feed: Feed }
  | { kind: 'delete'; feed: Feed };

export const FeedsPage = () => {
  const { t } = useI18n();
  const catalog = useCatalog<FeedAction, Feed>(list);
  const settings = useSettings();

  return (
    <section class="@container grid min-w-0 gap-6">
      <PageHeader
        title={t('nav.feeds')}
        actions={
          <CreateButton
            label={t('feeds.add')}
            ref={catalog.setCreateButton}
            onOpen={(opener) => catalog.open({ kind: 'add' }, opener)}
          />
        }
      />
      <AsyncBoundary>
        <FeedList
          feeds={catalog.items()}
          defaultMaxItems={settings().default_max_items}
          onAction={catalog.open}
        />
        <Show when={catalog.active()} keyed>
          {(action) => (
            <FeedDialog
              action={action}
              defaultMaxItems={settings().default_max_items}
              onClose={catalog.close}
              onChanged={catalog.reload}
            />
          )}
        </Show>
      </AsyncBoundary>
    </section>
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
        <div class="grid justify-items-center rounded-box border border-base-300 bg-base-100 pb-6">
          <EmptyState title={t('feeds.empty')} hint={t('feeds.emptyHint')} />
        </div>
      }
    >
      <ul
        class="min-w-0 divide-y divide-base-300 overflow-hidden rounded-box border border-base-300 bg-base-100"
        aria-label={t('feeds.list')}
      >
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
  const { t } = useI18n();
  const count = () => props.feed.max_items ?? props.defaultMaxItems;

  return (
    <li class="grid min-w-0 gap-3 px-4 py-3 sm:px-5 @2xl:grid-cols-[minmax(0,1fr)_auto] @2xl:items-start">
      <div class="grid min-w-0 gap-1">
        <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
          <h3 class="wrap-anywhere font-semibold">{props.feed.name}</h3>
          <span class="badge badge-ghost badge-sm tabular-nums">
            {props.feed.max_items === null
              ? t('fields.globalValue', {
                  value: count(),
                  unit: t('settings.unit.items'),
                })
              : t('feeds.itemCount', { count: count() })}
          </span>
        </div>
        <p class="font-mono text-xs wrap-anywhere text-base-content/70">
          {props.feed.url}
        </p>
        <div class="mt-1">
          <UsedBy scripts={props.feed.used_by} compact />
        </div>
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
    <div class="-my-1 flex flex-wrap items-center gap-1">
      <button
        type="button"
        class="btn btn-ghost btn-sm"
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
        class="btn btn-ghost btn-sm hover:bg-error/10 hover:text-error"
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

const UsedBy = (props: {
  scripts: Feed['used_by'];
  plainText?: boolean;
  compact?: boolean;
}) => {
  const { t } = useI18n();

  return (
    <Show
      when={props.scripts.length}
      fallback={
        <p
          class={
            props.compact
              ? 'text-sm text-base-content/70'
              : 'text-sm text-base-content/60'
          }
        >
          {t('feeds.unused')}
        </p>
      }
    >
      <div class="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-1 text-sm">
        <span
          class={
            props.compact ? 'text-base-content/70' : 'text-base-content/60'
          }
        >
          {props.compact ? t('feeds.usedByShort') : t('feeds.usedBy')}
        </span>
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
                    class="link link-hover link-primary wrap-anywhere"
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

const DeleteFeed = (props: {
  feed: Feed;
  onClose: () => void;
  onRemoved: () => void;
}) => {
  const { t } = useI18n();
  const { show } = useToast();
  const deletion = useConfirmedDelete(
    (signal) => remove(props.feed.id, signal),
    () => {
      show(() => t('feeds.deleted'));
      props.onRemoved();
    }
  );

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
