import { Errored, Loading, type ParentProps, Show } from 'solid-js';
import { useI18n } from '../i18n';
import { Icon, type IconName } from './icons';
import { useToast } from './toast';

const LoadingStatus = () => {
  const { t } = useI18n();

  return (
    <div class="flex items-center justify-center gap-3 p-10" role="status">
      <span class="loading loading-spinner loading-md text-primary" />
      <span class="text-base-content/70">{t('app.loading')}</span>
    </div>
  );
};

export const ErrorAlert = (props: { error: unknown }) => {
  const { translateError } = useI18n();

  return (
    <div role="alert" class="alert alert-error alert-soft">
      <Icon name="alert" class="size-5 shrink-0" />
      <span class="wrap-anywhere">{translateError(props.error)}</span>
    </div>
  );
};

const LoadError = (props: { error: unknown; retry: () => void }) => {
  const { t, translateError } = useI18n();

  return (
    <div
      role="alert"
      class="mx-auto my-6 grid max-w-md justify-items-center gap-3 rounded-box border border-error/30 bg-error/5 p-6 text-center"
    >
      <Icon name="alert" class="size-8 text-error" />
      <p class="font-semibold">{t('app.loadFailed')}</p>
      <p class="wrap-anywhere text-sm text-base-content/70">
        {translateError(props.error)}
      </p>
      <button class="btn btn-sm" type="button" onClick={props.retry}>
        <Icon name="refresh" />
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

export const EmptyState = (
  props: ParentProps<{ icon: IconName; title: string; body?: string }>
) => (
  <div class="grid justify-items-center gap-3 rounded-box border border-dashed border-base-300 bg-base-100 px-6 py-12 text-center">
    <span class="grid size-12 place-items-center rounded-full bg-primary/10 text-primary">
      <Icon name={props.icon} class="size-6" />
    </span>
    <h2 class="text-lg font-semibold">{props.title}</h2>
    <Show when={props.body}>
      <p class="max-w-md text-sm text-base-content/70">{props.body}</p>
    </Show>
    {props.children}
  </div>
);

export const CopyButton = (props: {
  text: string;
  label: string;
  class?: string;
  showLabel?: boolean;
}) => {
  const { t } = useI18n();
  const toast = useToast();
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(props.text);
      toast.show(t('copy.done'));
    } catch {
      toast.show(t('copy.failed'), 'error');
    }
  };

  return (
    <button
      type="button"
      class={props.class ?? 'btn btn-square btn-ghost btn-sm'}
      title={props.showLabel ? undefined : props.label}
      aria-label={props.showLabel ? undefined : props.label}
      onClick={() => void copy()}
    >
      <Icon name="copy" />
      <Show when={props.showLabel}>{props.label}</Show>
    </button>
  );
};
