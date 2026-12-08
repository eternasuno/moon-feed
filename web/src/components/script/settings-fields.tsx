import { Show } from 'solid-js';
import { ApiError } from '../../api/client';
import { useI18n } from '../../i18n';

export type SettingsField =
  | 'name'
  | 'feed_ids'
  | 'interval_min'
  | 'timeout_sec'
  | 'memory_mib'
  | 'cache_mib';

export const settingsField = (error: unknown): SettingsField | undefined => {
  const field = error instanceof ApiError ? error.field : undefined;
  switch (field) {
    case 'name':
    case 'feed_ids':
    case 'interval_min':
    case 'timeout_sec':
    case 'memory_mib':
    case 'cache_mib':
      return field;
  }
};

export const SettingsError = (props: { id: string; error: unknown }) => {
  const { translateError } = useI18n();

  return (
    <Show when={props.error}>
      <p id={props.id} class="text-sm text-error" role="alert">
        {translateError(props.error)}
      </p>
    </Show>
  );
};
