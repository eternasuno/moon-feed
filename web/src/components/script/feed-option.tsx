import { createUniqueId } from 'solid-js';
import type { Feed } from '../../api/types';
import { useI18n } from '../../i18n';

export const FeedOption = (props: {
  feed: Feed;
  checked: boolean;
  hidden: boolean;
  defaultMaxItems: number;
  errorId?: string;
}) => {
  const { t } = useI18n();
  const id = createUniqueId();
  const items = () => props.feed.max_items ?? props.defaultMaxItems;

  return (
    <li hidden={props.hidden}>
      <label class="flex cursor-pointer items-center gap-3 px-4 py-3 text-sm">
        <input
          type="checkbox"
          name="feed_ids"
          value={props.feed.id}
          class="checkbox checkbox-primary checkbox-sm shrink-0"
          defaultChecked={props.checked}
          aria-labelledby={`${id}-name`}
          aria-invalid={props.errorId ? 'true' : undefined}
          aria-describedby={[`${id}-url ${id}-items`, props.errorId]
            .filter(Boolean)
            .join(' ')}
        />
        <span class="grid min-w-0 flex-1">
          <span id={`${id}-name`} class="wrap-anywhere font-medium">
            {props.feed.name}
          </span>
          <span
            id={`${id}-url`}
            class="truncate font-mono text-xs text-base-content/70"
          >
            {props.feed.url}
          </span>
        </span>
        <span
          id={`${id}-items`}
          class="shrink-0 text-xs text-base-content/70 tabular-nums"
        >
          {t('feeds.itemCount', { count: items() })}
        </span>
      </label>
    </li>
  );
};
