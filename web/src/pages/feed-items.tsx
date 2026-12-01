import {
  affects,
  createMemo,
  createSignal,
  For,
  isPending,
  refresh,
  Show,
} from 'solid-js';
import { getFeedItems } from '../api/feeds';
import type { TrackedItem } from '../api/types';
import { AsyncBoundary, EmptyState } from '../components/feedback';
import { Icon } from '../components/icons';
import { safeHttpUrl } from '../format';
import { useI18n } from '../i18n';
import { withAbort } from '../resources';
import { useFeed } from './feed-detail';

const statuses = [
  'processing',
  'processed',
  'filtered',
  'failed',
  'pending',
] as const;

type ItemStatus = (typeof statuses)[number];

type Filter = ItemStatus | 'all';

const itemStatus = (item: TrackedItem): ItemStatus =>
  item.processing ? 'processing' : (item.output?.status ?? 'pending');

const badgeClasses: Record<ItemStatus, string> = {
  processing: 'badge-info',
  processed: 'badge-success',
  filtered: 'badge-neutral',
  failed: 'badge-error',
  pending: 'badge-ghost',
};

export const FeedItemsPage = () => (
  <AsyncBoundary>
    <LoadedItems />
  </AsyncBoundary>
);

const LoadedItems = () => {
  const { t } = useI18n();
  const { feed } = useFeed();
  const items = createMemo(
    () => withAbort((signal) => getFeedItems(feed().id, signal)),
    { name: 'feed items' }
  );
  const [filter, setFilter] = createSignal<Filter>('all', {
    name: 'item filter',
  });
  const visible = () =>
    filter() === 'all'
      ? items()
      : items().filter((item) => itemStatus(item) === filter());
  const reload = () => {
    affects(items);
    void refresh(items);
  };

  return (
    <div class="grid gap-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <Show when={items().length} fallback={<span />}>
          <StatusFilter items={items()} value={filter()} onChange={setFilter} />
        </Show>
        <button
          type="button"
          class="btn btn-ghost btn-sm"
          disabled={isPending(items)}
          onClick={reload}
        >
          <Icon name="refresh" />
          {t(isPending(items) ? 'items.refreshing' : 'items.refresh')}
        </button>
      </div>
      <Show
        when={items().length}
        fallback={<EmptyState icon="list" title={t('items.empty')} />}
      >
        <ItemList items={visible()} />
      </Show>
    </div>
  );
};

const StatusFilter = (props: {
  items: Array<TrackedItem>;
  value: Filter;
  onChange: (filter: Filter) => void;
}) => {
  const { t } = useI18n();
  const count = (status: ItemStatus) =>
    props.items.filter((item) => itemStatus(item) === status).length;
  const label = (filter: Filter) =>
    filter === 'all' ? t('items.filter.all') : t(`items.status.${filter}`);
  const total = (filter: Filter) =>
    filter === 'all' ? props.items.length : count(filter);

  return (
    <fieldset class="flex flex-wrap gap-1">
      <legend class="sr-only">{t('items.filter')}</legend>
      <For each={['all', ...statuses] as const}>
        {(option) => (
          <Show when={option === 'all' || total(option) > 0}>
            <button
              type="button"
              class={[
                'btn btn-sm gap-2',
                props.value === option ? 'btn-primary' : 'btn-ghost',
              ]}
              aria-pressed={props.value === option ? 'true' : 'false'}
              onClick={() => props.onChange(option)}
            >
              {label(option)}
              <span class="badge badge-sm">{total(option)}</span>
            </button>
          </Show>
        )}
      </For>
    </fieldset>
  );
};

const ItemList = (props: { items: Array<TrackedItem> }) => {
  const { t } = useI18n();

  return (
    <Show
      when={props.items.length}
      fallback={
        <p class="rounded-box bg-base-100 p-6 text-center text-base-content/70">
          {t('items.noMatches')}
        </p>
      }
    >
      <ol class="divide-y divide-base-300 overflow-hidden rounded-box border border-base-300 bg-base-100">
        <For each={props.items} keyed={(item) => item.id}>
          {(item) => <ItemRow item={item()} />}
        </For>
      </ol>
    </Show>
  );
};

const ItemRow = (props: { item: TrackedItem }) => {
  const { t } = useI18n();
  const status = () => itemStatus(props.item);

  return (
    <li class="grid grid-cols-[2.5rem_minmax(0,1fr)_auto] items-start gap-3 px-4 py-3">
      <span class="pt-0.5 text-right font-mono text-sm text-base-content/50">
        {props.item.position}
      </span>
      <div class="grid min-w-0 gap-1">
        <ItemTitle
          title={props.item.output?.item.title}
          url={props.item.output?.item.link}
        />
        <Show when={props.item.output?.item.pubDate}>
          {(date) => <p class="text-xs text-base-content/60">{date()}</p>}
        </Show>
        <Show when={status() === 'failed'}>
          <FailureDetails error={props.item.output?.error ?? null} />
        </Show>
      </div>
      <span class={['badge badge-soft badge-sm', badgeClasses[status()]]}>
        <Show when={status() === 'processing'}>
          <span class="loading loading-spinner loading-xs" />
        </Show>
        {t(`items.status.${status()}`)}
      </span>
    </li>
  );
};

const ItemTitle = (props: { title?: string; url?: string }) => {
  const { t } = useI18n();
  const label = () => props.title || props.url || t('items.untitled');

  return (
    <Show
      when={safeHttpUrl(props.url)}
      fallback={<span class="font-medium wrap-anywhere">{label()}</span>}
    >
      {(href) => (
        <a
          class="link link-hover font-medium wrap-anywhere"
          href={href()}
          target="_blank"
          rel="noopener noreferrer"
        >
          {label()}
        </a>
      )}
    </Show>
  );
};

const FailureDetails = (props: { error: string | null }) => {
  const { t } = useI18n();

  return (
    <div class="grid gap-1 text-sm">
      <Show when={props.error}>
        {(error) => (
          <details class="rounded-field bg-error/5">
            <summary class="cursor-pointer px-2 py-1 text-error">
              {t('items.error')}
            </summary>
            <pre class="overflow-x-auto px-2 pb-2 text-xs whitespace-pre-wrap wrap-anywhere">
              {error()}
            </pre>
          </details>
        )}
      </Show>
      <p class="text-base-content/60">{t('items.waiting')}</p>
    </div>
  );
};
