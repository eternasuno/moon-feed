import { Errored, Loading, type ParentProps, Show } from 'solid-js';
import { useI18n } from '../i18n';
import { usePageSignal } from '../resources';
import { Icon, type IconName } from './icons';
import { useToast } from './toast';

export const LoadingStatus = () => {
  const { t } = useI18n();

  return (
    <p class="flex items-center gap-2 p-4" role="status">
      <span class="loading loading-spinner loading-sm" aria-hidden="true" />
      {t('app.loading')}
    </p>
  );
};

export const ErrorAlert = (props: { error: unknown; id?: string }) => {
  const { translateError } = useI18n();

  return (
    <p id={props.id} role="alert" class="alert alert-error wrap-anywhere">
      {translateError(props.error)}
    </p>
  );
};

export const LoadError = (props: { error: unknown; retry: () => void }) => {
  const { t } = useI18n();

  return (
    <div class="flex flex-col items-start gap-3">
      <ErrorAlert error={props.error} />
      <button
        class="btn btn-sm border-base-300 bg-base-100 hover:bg-base-200"
        type="button"
        onClick={() => props.retry()}
      >
        {t('app.retry')}
      </button>
    </div>
  );
};

export const AsyncBoundary = (props: ParentProps<{ on?: unknown }>) => (
  <Errored
    fallback={(error, reset) => <LoadError error={error()} retry={reset} />}
  >
    <Loading on={props.on} fallback={<LoadingStatus />}>
      {props.children}
    </Loading>
  </Errored>
);

export const EmptyState = (props: {
  title: string;
  hint?: string;
  icon?: IconName;
}) => (
  <div class="grid justify-items-center gap-2 p-6 text-center text-base-content/70">
    <Show when={props.icon}>
      {(icon) => <Icon name={icon()} class="size-5" />}
    </Show>
    <p class="font-medium">{props.title}</p>
    <Show when={props.hint}>
      <p class="text-sm">{props.hint}</p>
    </Show>
  </div>
);

export const CopyButton = (props: {
  text: string;
  label: string;
  class?: string;
  showLabel?: boolean;
}) => {
  const { t } = useI18n();
  const { show } = useToast();
  const signal = usePageSignal();
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(props.text);
    } catch {
      if (!signal.aborted) {
        show(() => t('copy.failed'), 'error');
      }

      return;
    }

    if (!signal.aborted) {
      show(() => t('copy.done'));
    }
  };

  return (
    <button
      type="button"
      class={props.class ?? 'btn btn-ghost btn-sm'}
      aria-label={props.label}
      title={props.showLabel ? undefined : props.label}
      onClick={() => void copy()}
    >
      <Icon name="copy" class="size-4" />
      <Show when={props.showLabel}>{props.label}</Show>
    </button>
  );
};
