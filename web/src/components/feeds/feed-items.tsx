import {
  createMemo,
  createSignal,
  Errored,
  For,
  isPending,
  Loading,
  onCleanup,
  Show,
} from 'solid-js';
import { getFeedItems } from '../../feeds-api';
import { useI18n } from '../../i18n';
import type { TrackedItem } from '../../types';
import { LoadError, LoadingStatus } from '../layout';

export const FeedItems = (props: { feedId: string }) => (
  <Errored
    fallback={(error, reset) => <LoadError error={error()} retry={reset} />}
  >
    <Loading fallback={<LoadingStatus />}>
      <LoadedItems feedId={props.feedId} />
    </Loading>
  </Errored>
);

const LoadedItems = (props: { feedId: string }) => {
  const { t } = useI18n();
  const [revision, setRevision] = createSignal(0);
  const items = createMemo(async () => {
    revision();
    const controller = new AbortController();
    onCleanup(() => controller.abort());
    const rows = await getFeedItems(props.feedId, controller.signal);

    return rows?.sort((a, b) => a.position - b.position) ?? [];
  });
  const pending = () => isPending(items);

  return (
    <div class="grid gap-4">
      <div class="flex justify-end">
        <button
          type="button"
          class="btn btn-sm"
          disabled={pending()}
          onClick={() => setRevision((value) => value + 1)}
        >
          {t(pending() ? 'feeds.refreshing' : 'feeds.refresh')}
        </button>
      </div>
      <ItemsTable items={items()} />
    </div>
  );
};

const ItemsTable = (props: { items: Array<TrackedItem> }) => {
  const { t } = useI18n();

  return (
    <Show
      when={props.items.length}
      fallback={<p class="rounded-box bg-base-100 p-6">{t('feeds.noItems')}</p>}
    >
      <div class="overflow-x-auto rounded-box border border-base-300 bg-base-100">
        <table class="table">
          <thead>
            <tr>
              <th scope="col">{t('feeds.position')}</th>
              <th scope="col">{t('feeds.item')}</th>
              <th scope="col">{t('feeds.status')}</th>
            </tr>
          </thead>
          <tbody>
            <For each={props.items} keyed={(item) => item.id}>
              {(item) => <ItemRow item={item()} />}
            </For>
          </tbody>
        </table>
      </div>
    </Show>
  );
};

const statusClasses = {
  processing: 'badge-info',
  processed: 'badge-success',
  filtered: 'badge-neutral',
  failed: 'badge-error',
  pending: 'badge-ghost',
} as const;

const ItemRow = (props: { item: TrackedItem }) => {
  const { t } = useI18n();
  const status = () =>
    props.item.processing
      ? 'processing'
      : (props.item.output?.status ?? 'pending');

  return (
    <tr>
      <th scope="row">{props.item.position}</th>
      <td>
        <ItemLink
          title={props.item.output?.item.title}
          url={props.item.output?.item.link}
        />
      </td>
      <td>
        <span class={['badge', statusClasses[status()]]}>
          {t(`feeds.${status()}`)}
        </span>
        <Show when={status() === 'failed'}>
          <div class="mt-1 wrap-anywhere text-sm">
            <Show when={props.item.output?.error}>
              {(error) => <p class="text-error">{error()}</p>}
            </Show>
            <p>{t('feeds.waiting')}</p>
          </div>
        </Show>
      </td>
    </tr>
  );
};

const ItemLink = (props: { title?: string; url?: string }) => {
  const { t } = useI18n();
  const label = () => props.title || props.url || t('feeds.none');
  const href = createMemo(() => {
    if (!props.url) return undefined;

    try {
      const url = new URL(props.url);

      return url.protocol === 'https:' || url.protocol === 'http:'
        ? url.href
        : undefined;
    } catch {
      return undefined;
    }
  });

  return (
    <Show when={href()} fallback={<span class="wrap-anywhere">{label()}</span>}>
      {(url) => (
        <a
          class="link wrap-anywhere"
          href={url()}
          target="_blank"
          rel="noopener noreferrer"
        >
          {label()}
        </a>
      )}
    </Show>
  );
};
