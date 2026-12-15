import { For, Show } from 'solid-js';
import { remove } from '../api/feeds';
import type { Feed } from '../api/types';
import { useConfirmedDelete } from '../components/catalog';
import { ConfirmDialog } from '../components/confirm-dialog';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';

export const UsedBy = (props: {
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

export const DeleteFeed = (props: {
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
