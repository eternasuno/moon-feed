import { For, Show } from 'solid-js';
import { list } from '../api/feeds';
import type { Feed } from '../api/types';
import { CreateButton, useCatalog } from '../components/catalog';
import { AsyncBoundary, EmptyState } from '../components/feedback';
import { PageHeader } from '../components/page-header';
import { useI18n } from '../i18n';
import { useSettings } from '../resources';
import { DeleteFeed, UsedBy } from './feed-delete';
import { FeedEditor } from './feed-editor';
import { FeedImport } from './feed-import';

type FeedAction =
  | { kind: 'import' }
  | { kind: 'add' }
  | { kind: 'edit'; feed: Feed }
  | { kind: 'delete'; feed: Feed };

export const FeedsPage = () => {
  const catalog = useCatalog<FeedAction, Feed>(list);
  const settings = useSettings();
  let importButton: HTMLButtonElement | undefined;
  const closeImport = (imported: boolean) => {
    if (imported) return catalog.reload(importButton);
    catalog.close();
  };

  return (
    <section class="@container grid min-w-0 gap-6">
      <FeedHeader
        onAction={catalog.open}
        setCreateButton={catalog.setCreateButton}
        setImportButton={(element) => {
          importButton = element;
        }}
      />
      <AsyncBoundary>
        <FeedList
          feeds={catalog.items()}
          defaultMaxItems={settings().default_max_items}
          onAction={catalog.open}
        />
        <Show when={catalog.active()} keyed>
          {(action) =>
            action.kind === 'import' ? (
              <FeedImport feeds={catalog.items()} onClose={closeImport} />
            ) : (
              <FeedDialog
                action={action}
                defaultMaxItems={settings().default_max_items}
                onClose={catalog.close}
                onChanged={catalog.reload}
              />
            )
          }
        </Show>
      </AsyncBoundary>
    </section>
  );
};

const FeedHeader = (props: {
  onAction: (action: FeedAction, trigger: HTMLButtonElement) => void;
  setCreateButton: (element: HTMLButtonElement) => void;
  setImportButton: (element: HTMLButtonElement) => void;
}) => {
  const { t } = useI18n();

  return (
    <PageHeader
      title={t('nav.feeds')}
      actions={
        <div class="flex flex-wrap gap-2">
          <ImportButton ref={props.setImportButton} onAction={props.onAction} />
          <CreateButton
            label={t('feeds.add')}
            ref={props.setCreateButton}
            onOpen={(opener) => props.onAction({ kind: 'add' }, opener)}
          />
        </div>
      }
    />
  );
};

const ImportButton = (props: {
  ref?: (element: HTMLButtonElement) => void;
  onAction: (action: FeedAction, trigger: HTMLButtonElement) => void;
}) => {
  const { t } = useI18n();

  return (
    <button
      ref={props.ref}
      type="button"
      class="btn btn-outline"
      aria-haspopup="dialog"
      onClick={(event) =>
        props.onAction({ kind: 'import' }, event.currentTarget)
      }
    >
      {t('feeds.import')}
    </button>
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
          <ImportButton onAction={props.onAction} />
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
