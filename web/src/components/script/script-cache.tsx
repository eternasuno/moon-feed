import {
  createEffect,
  createMemo,
  createSignal,
  For,
  onCleanup,
  Show,
} from 'solid-js';
import { listCache } from '../../api/scripts';
import type { CachePage } from '../../api/types';
import { formatBytes } from '../../format';
import { useI18n } from '../../i18n';
import { usePageSignal, withAbort } from '../../resources';
import { AsyncBoundary, EmptyState, ErrorAlert } from '../feedback';
import { CacheRow } from './cache-entry';
import { DeleteSelection } from './delete-cache';

type CacheProps = { scriptId: string; limit: number };

type QueryProps = CacheProps & { prefix: string; refresh: () => void };

export const ScriptCache = (props: CacheProps) => {
  const { t } = useI18n();
  const [query, setQuery] = createSignal<{ prefix: string } | null>(
    { prefix: '' },
    { name: 'cache query' }
  );
  let timer: number | undefined;
  let prefix = '';
  const refresh = () => {
    window.clearTimeout(timer);
    setQuery({ prefix });
  };
  const search = (value: string) => {
    prefix = value;
    setQuery(null);
    window.clearTimeout(timer);
    timer = window.setTimeout(refresh, 350);
  };
  onCleanup(() => window.clearTimeout(timer));

  return (
    <div
      class="grid min-w-0 gap-4"
      onInput={(event) => event.stopPropagation()}
      onChange={(event) => event.stopPropagation()}
    >
      <div class="flex flex-wrap items-center gap-2">
        <input
          type="text"
          class="input min-w-0 flex-1"
          aria-label={t('script.cachePrefix')}
          placeholder={t('script.cachePrefix')}
          onKeyDown={(event) => {
            if (event.key === 'Enter') event.preventDefault();
          }}
          onInput={(event) => search(event.currentTarget.value)}
        />
        <button type="button" class="btn btn-sm" onClick={refresh}>
          {t('script.cacheRefresh')}
        </button>
      </div>
      <Show keyed when={query()}>
        {({ prefix }) => (
          <AsyncBoundary>
            <CacheResults {...props} prefix={prefix} refresh={refresh} />
          </AsyncBoundary>
        )}
      </Show>
    </div>
  );
};

const CacheResults = (props: QueryProps) => {
  const first = createMemo(
    () => {
      const { scriptId, prefix } = props;

      return withAbort((signal) => listCache(scriptId, prefix, null, signal));
    },
    { name: 'first cache page' }
  );

  return (
    <Show keyed when={first()}>
      {(page) => <CacheList {...props} first={page} />}
    </Show>
  );
};

const useCachePages = (props: QueryProps & { first: CachePage }) => {
  const [page, setPage] = createSignal(() => props.first, {
    name: 'loaded cache entries',
  });
  const [pending, setPending] = createSignal(false, {
    name: 'loading more cache entries',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'cache pagination error',
  });
  const signal = usePageSignal();
  const loadMore = async () => {
    const { next_after, entries } = page();
    if (pending() || next_after === null) return;

    setPending(true);
    setError(null);
    try {
      const next = await listCache(
        props.scriptId,
        props.prefix,
        next_after,
        signal
      );
      signal.throwIfAborted();
      setPage({ ...next, entries: entries.concat(next.entries) });
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    }

    if (!signal.aborted) setPending(false);
  };

  return { page, pending, error, loadMore };
};

const CacheList = (props: QueryProps & { first: CachePage }) => {
  const { t } = useI18n();
  const pages = useCachePages(props);
  const empty = () =>
    pages.page().total_count ? 'script.cacheNoMatch' : 'script.cacheEmpty';

  return (
    <div class="grid min-w-0 gap-3">
      <Usage page={pages.page()} limit={props.limit} />
      <Show
        when={pages.page().entries.length}
        fallback={<EmptyState title={t(empty())} />}
      >
        <CacheRows {...props} page={pages.page()} />
      </Show>
      <Show when={pages.error()}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
      <Show when={pages.page().next_after !== null}>
        <button
          type="button"
          class="btn btn-sm justify-self-center"
          disabled={pages.pending()}
          aria-busy={pages.pending() ? 'true' : 'false'}
          onClick={() => void pages.loadMore()}
        >
          <Show when={pages.pending()}>
            <span class="loading loading-spinner loading-xs" />
          </Show>
          {t(pages.error() ? 'app.retry' : 'script.cacheMore')}
        </button>
      </Show>
    </div>
  );
};

const Usage = (props: { page: CachePage; limit: number }) => {
  const { t, locale } = useI18n();

  return (
    <p class="text-sm">
      {t(
        props.page.total_count === 1
          ? 'script.cacheUsageOne'
          : 'script.cacheUsage',
        {
          used: formatBytes(props.page.total_bytes),
          limit: props.limit,
          count: props.page.total_count.toLocaleString(locale()),
        }
      )}
    </p>
  );
};

const CacheRows = (props: QueryProps & { page: CachePage }) => {
  const { t } = useI18n();
  const [selected, setSelected] = createSignal(new Set<string>(), {
    name: 'selected cache entries',
  });
  const toggle = (id: string, checked: boolean) => {
    const next = new Set(selected());
    if (checked) next.add(id);
    else next.delete(id);
    setSelected(next);
  };
  const toggleAll = (checked: boolean) => {
    setSelected(
      new Set(checked ? props.page.entries.map((entry) => entry.id) : [])
    );
  };

  return (
    <div class="min-w-0 divide-y divide-base-300 rounded-box border border-base-300 bg-base-100">
      <div class="flex flex-wrap items-center gap-3 px-3 py-2 text-sm">
        <SelectAll
          count={selected().size}
          total={props.page.entries.length}
          toggle={toggleAll}
        />
        <Show when={selected().size}>
          <DeleteSelection
            scriptId={props.scriptId}
            selected={selected()}
            refresh={props.refresh}
          />
        </Show>
      </div>
      <ul class="divide-y divide-base-300" aria-label={t('script.cacheTab')}>
        <For each={props.page.entries}>
          {(entry) => (
            <CacheRow
              scriptId={props.scriptId}
              entry={entry}
              selected={selected().has(entry.id)}
              toggle={toggle}
            />
          )}
        </For>
      </ul>
    </div>
  );
};

const SelectAll = (props: {
  count: number;
  total: number;
  toggle: (checked: boolean) => void;
}) => {
  const { t } = useI18n();
  let input: HTMLInputElement | undefined;
  createEffect(
    () => props.count > 0 && props.count < props.total,
    (mixed) => {
      if (input) input.indeterminate = mixed;
    },
    { name: 'partial cache selection' }
  );

  return (
    <label class="flex min-h-8 cursor-pointer items-center gap-3">
      <input
        ref={input}
        type="checkbox"
        class="checkbox"
        checked={props.count === props.total}
        onChange={(event) => props.toggle(event.currentTarget.checked)}
      />
      {t('script.cacheAll')}
    </label>
  );
};
