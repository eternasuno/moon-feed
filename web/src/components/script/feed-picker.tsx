import {
  createMemo,
  createSignal,
  createUniqueId,
  For,
  flush,
  Show,
} from 'solid-js';
import { useI18n } from '../../i18n';
import { FieldError, fieldError } from '../form-fields';
import { Icon } from '../icons';
import { FeedOption } from './feed-option';
import type { Workspace } from './use-workspace';

type PickerProps = { workspace: Workspace };

export const FeedPicker = (props: PickerProps) => {
  const { t } = useI18n();
  const id = createUniqueId();
  const error = () =>
    fieldError(props.workspace.errors.fieldError(), 'feed_ids');
  const [selected, setSelected] = createSignal(
    () => new Set(props.workspace.saved().feed_ids)
  );
  const names = createMemo(() =>
    props.workspace.feeds
      .filter((feed) => selected().has(feed.id))
      .map((feed) => feed.name)
  );
  const label = () => {
    const count = names().length;
    if (!count) return t('script.feedsNone');
    if (count > 2) return t('script.feedsCount', { count });
    return names().join(', ');
  };

  return (
    <>
      <button
        type="button"
        class="btn btn-ghost btn-sm min-w-0 max-w-full shrink [anchor-name:--feed-picker]"
        popovertarget={id}
        disabled={props.workspace.blocked()}
        aria-label={`${t('script.feeds')}: ${label()}`}
        aria-invalid={error() ? 'true' : undefined}
        title={names().join(', ') || label()}
      >
        <Icon name="rss" />
        <span class="max-w-72 truncate">{label()}</span>
        <Icon name="chevron" />
      </button>
      <FeedPanel
        id={id}
        workspace={props.workspace}
        error={error()}
        selected={selected()}
        onSelect={setSelected}
      />
    </>
  );
};

type PanelProps = PickerProps & {
  id: string;
  error: unknown;
  selected: Set<string>;
  onSelect: (ids: Set<string>) => void;
};

const FeedPanel = (props: PanelProps) => {
  const { t } = useI18n();
  const [query, setQuery] = createSignal('');
  const attach = (panel: HTMLDivElement) => {
    props.workspace.refs.revealFeeds = () => {
      setQuery('');
      flush();
      if (!panel.matches(':popover-open')) {
        props.workspace
          .form()
          ?.querySelector<HTMLButtonElement>(`[popovertarget="${props.id}"]`)
          ?.focus();
        panel.showPopover();
      }
    };
  };
  return (
    <div
      ref={attach}
      id={props.id}
      popover="auto"
      class="fixed inset-auto mx-0 my-1 max-sm:left-4 max-h-[60vh] w-[calc(100vw-2rem)] overflow-y-auto rounded-box border border-base-300 bg-base-100 p-3 text-base-content shadow-lg [position-anchor:--feed-picker] [position-area:bottom_span-all] [position-try-fallbacks:flip-block,flip-inline,flip-block_flip-inline] sm:w-88 sm:[position-area:bottom_span-right]"
      onToggle={(event) => {
        const panel = event.currentTarget;
        if (
          event.newState === 'open' &&
          !panel.contains(document.activeElement)
        ) {
          panel.querySelector('input')?.focus();
        }
      }}
    >
      <fieldset disabled={props.workspace.blocked()} class="min-w-0">
        <FeedSearch query={query()} search={setQuery} />
        <FieldError id={`${props.id}-error`} error={props.error} />
        <FeedList {...props} query={query()} />
      </fieldset>
      <a class="link text-sm" href="/feeds">
        {t('script.manageFeeds')}
      </a>
    </div>
  );
};

const FeedSearch = (props: {
  query: string;
  search: (value: string) => void;
}) => {
  const { t } = useI18n();
  return (
    <div
      onInput={(event) => event.stopPropagation()}
      onChange={(event) => event.stopPropagation()}
    >
      <input
        type="search"
        class="input input-sm w-full"
        aria-label={t('script.feedSearch')}
        placeholder={t('script.feedSearch')}
        value={props.query}
        onKeyDown={(event) => {
          if (event.key === 'Enter') event.preventDefault();
        }}
        onInput={(event) => {
          event.stopPropagation();
          props.search(event.currentTarget.value);
        }}
        onChange={(event) => event.stopPropagation()}
      />
    </div>
  );
};

const FeedList = (props: PanelProps & { query: string }) => {
  const { t } = useI18n();
  const matches = createMemo(() => {
    const query = props.query.toLowerCase();
    return new Set(
      props.workspace.feeds.filter(
        (feed) =>
          feed.name.toLowerCase().includes(query) ||
          feed.url.toLowerCase().includes(query)
      )
    );
  });
  return (
    <fieldset
      class="my-3 min-w-0 text-sm"
      aria-label={t('script.feeds')}
      onChange={(event) => {
        const checked =
          event.currentTarget.querySelectorAll<HTMLInputElement>(
            'input:checked'
          );
        props.onSelect(new Set(Array.from(checked, (input) => input.value)));
      }}
    >
      <Show when={!matches().size}>
        {props.workspace.feeds.length
          ? t('script.feedNoMatch')
          : t('script.noFeeds')}
      </Show>
      <ul
        hidden={!matches().size}
        class="divide-y divide-base-300 rounded-box border border-base-300"
      >
        <For each={props.workspace.feeds}>
          {(feed) => (
            <FeedOption
              feed={feed}
              hidden={!matches().has(feed)}
              checked={props.selected.has(feed.id)}
              defaultMaxItems={props.workspace.defaultMaxItems}
              errorId={props.error ? `${props.id}-error` : undefined}
            />
          )}
        </For>
      </ul>
    </fieldset>
  );
};
