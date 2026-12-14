import { createSignal, For, Show } from 'solid-js';
import type { TrialResult } from '../../api/types';
import { formatDateTime, safeHttpUrl } from '../../format';
import { useI18n } from '../../i18n';
import { Icon } from '../icons';
import { RelativeTime } from '../time';

type TrialItem = NonNullable<TrialResult['feed']>['items'][number];

export const TrialResultLink = (props: { link: string; class?: string }) => (
  <Show
    when={safeHttpUrl(props.link)}
    fallback={
      <span class={['text-base-content/70', props.class]}>{props.link}</span>
    }
  >
    {(url) => (
      <a
        class={['link link-hover link-primary', props.class]}
        href={url()}
        target="_blank"
        rel="noreferrer"
      >
        {props.link}
      </a>
    )}
  </Show>
);

export const TrialItems = (props: { items: Array<TrialItem> }) => {
  const { t } = useI18n();
  const [open, setOpen] = createSignal<ReadonlySet<number>>(new Set(), {
    name: 'open trial items',
  });
  const allOpen = () => open().size === props.items.length;
  const setRowOpen = (index: number, value: boolean) =>
    setOpen((current) => {
      if (current.has(index) === value) return current;

      const next = new Set(current);
      if (value) next.add(index);
      else next.delete(index);

      return next;
    });
  const toggleAll = () =>
    setOpen(allOpen() ? new Set<number>() : new Set(props.items.keys()));

  return (
    <section class="grid min-w-0 gap-2">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h3 class="flex items-center gap-2 text-sm font-semibold">
          {t('script.items')}
          <span class="badge badge-ghost badge-sm tabular-nums">
            {props.items.length}
          </span>
        </h3>
        <Show when={props.items.length > 1}>
          <button
            type="button"
            class="btn btn-ghost btn-xs"
            onClick={toggleAll}
          >
            {t(allOpen() ? 'script.collapseAll' : 'script.expandAll')}
          </button>
        </Show>
      </div>
      <Show
        when={props.items.length}
        fallback={
          <p class="text-sm text-base-content/70">{t('script.noItems')}</p>
        }
      >
        <ul class="grid gap-0.5">
          <For each={props.items} keyed={false}>
            {(item, index) => (
              <TrialItemRow
                item={item()}
                open={open().has(index)}
                onToggle={(value) => setRowOpen(index, value)}
              />
            )}
          </For>
        </ul>
      </Show>
    </section>
  );
};

const TrialItemRow = (props: {
  item: TrialItem;
  open: boolean;
  onToggle: (open: boolean) => void;
}) => {
  const { t } = useI18n();

  return (
    <li class="min-w-0 text-sm">
      <details
        class="group rounded-field open:bg-base-200/60"
        open={props.open}
        onToggle={(event) => props.onToggle(event.currentTarget.open)}
      >
        <summary class="flex cursor-pointer list-none items-center gap-3 rounded-field px-2 py-2 transition-colors hover:bg-base-200/60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary motion-reduce:transition-none [&::-webkit-details-marker]:hidden">
          <Icon
            name="chevron"
            class="size-4 shrink-0 -rotate-90 text-base-content/50 transition-transform group-open:rotate-0 motion-reduce:transition-none"
          />
          <h4 class="min-w-0 flex-1 font-normal line-clamp-1 wrap-anywhere group-open:font-semibold group-open:line-clamp-none">
            {props.item.title || t('script.untitled')}
          </h4>
          <span class="shrink-0 text-xs text-base-content/60 tabular-nums">
            <RelativeTime value={props.item.pub_date} />
          </span>
        </summary>
        <TrialItemBody item={props.item} />
      </details>
    </li>
  );
};

const TrialItemBody = (props: { item: TrialItem }) => {
  const { t, locale } = useI18n();

  return (
    <div class="grid min-w-0 gap-3 pr-3 pb-4 pl-9 wrap-anywhere">
      <div class="grid gap-1 text-xs text-base-content/60">
        <p class="flex flex-wrap gap-x-3 gap-y-1">
          <span class="tabular-nums">
            {formatDateTime(props.item.pub_date, locale())}
          </span>
          <Show when={props.item.link}>
            <TrialResultLink link={props.item.link} />
          </Show>
        </p>
        <Show when={props.item.guid}>
          <p class="font-mono text-base-content/50">GUID: {props.item.guid}</p>
        </Show>
      </div>
      <Show
        when={props.item.description}
        fallback={<p class="text-base-content/60">{t('script.noContent')}</p>}
      >
        {(description) => (
          // Trial descriptions are sanitized by the server using its RSS output policy.
          <div
            class="prose prose-sm max-w-none min-w-0 leading-relaxed [&_img]:max-w-full [&_img]:rounded-field [&_pre]:overflow-x-auto [&_table]:block [&_table]:overflow-x-auto"
            innerHTML={description()}
          />
        )}
      </Show>
    </div>
  );
};
