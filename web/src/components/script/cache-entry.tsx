import { createMemo, createSignal, Show } from 'solid-js';
import { getCacheEntry } from '../../api/scripts';
import type { CacheEntry, CacheEntryDetail } from '../../api/types';
import { formatBytes } from '../../format';
import { useI18n } from '../../i18n';
import { withAbort } from '../../resources';
import { AsyncBoundary, CopyButton } from '../feedback';
import { RelativeTime } from '../time';

type RowProps = {
  scriptId: string;
  entry: CacheEntry;
  selected: boolean;
  toggle: (id: string, checked: boolean) => void;
};

export const CacheRow = (props: RowProps) => {
  const { t } = useI18n();
  const [opened, setOpened] = createSignal(false, {
    name: 'cache value requested',
  });

  return (
    <li class="flex items-start gap-3 px-3 py-3 text-sm">
      <input
        type="checkbox"
        class="checkbox"
        aria-label={t('script.cacheSelect', { key: props.entry.key })}
        checked={props.selected}
        onChange={(event) =>
          props.toggle(props.entry.id, event.currentTarget.checked)
        }
      />
      <details
        class="min-w-0 flex-1"
        onToggle={(event) => {
          if (event.currentTarget.open) setOpened(true);
        }}
      >
        <summary class="cursor-pointer">
          <CacheSnapshot entry={props.entry} />
        </summary>
        <Show when={opened()}>
          <AsyncBoundary>
            <CacheValue scriptId={props.scriptId} entryId={props.entry.id} />
          </AsyncBoundary>
        </Show>
      </details>
    </li>
  );
};

const CacheSnapshot = (props: { entry: CacheEntry }) => (
  <span class="inline-flex w-[90%] flex-col gap-x-3 align-top leading-6 sm:flex-row">
    <code class="min-w-0 truncate sm:flex-1" title={props.entry.key}>
      {props.entry.key}
    </code>
    <span class="flex flex-wrap gap-x-3 text-base-content/70">
      <span>{formatBytes(props.entry.size_bytes)}</span>
      <RelativeTime value={props.entry.created_at} />
    </span>
  </span>
);

const CacheValue = (props: { scriptId: string; entryId: string }) => {
  const entry = createMemo(
    () => {
      const { scriptId, entryId } = props;

      return withAbort((signal) => getCacheEntry(scriptId, entryId, signal));
    },
    { name: 'cache entry detail' }
  );

  return <ValuePreview entry={entry()} />;
};

const ValuePreview = (props: { entry: CacheEntryDetail }) => {
  const { t } = useI18n();

  return (
    <div class="mt-3 grid min-w-0 gap-2">
      <Show when={props.entry.truncated}>
        <p>
          {t('script.cacheTruncated', {
            size: formatBytes(props.entry.size_bytes),
          })}
        </p>
      </Show>
      <div class="group relative min-w-0">
        <section
          aria-label={t('script.cacheValue')}
          // biome-ignore lint/a11y/noNoninteractiveTabindex: keyboard scrolling of large cache values
          tabindex={0}
          class="max-h-80 overflow-auto rounded-box bg-base-200 py-3 pr-16 pl-3 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <pre class="text-xs leading-relaxed whitespace-pre-wrap wrap-anywhere">
            {props.entry.value}
          </pre>
        </section>
        <CopyButton
          class="btn btn-sm btn-square absolute top-2 right-6 border-base-300 bg-base-100 shadow-sm hover:opacity-100 pointer-fine:opacity-0 group-focus-within:opacity-100 group-hover:opacity-100"
          text={props.entry.value}
          label={t('script.cacheCopy')}
        />
      </div>
    </div>
  );
};
