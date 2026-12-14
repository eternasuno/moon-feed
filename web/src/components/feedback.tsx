import {
  createSignal,
  Errored,
  Loading,
  onCleanup,
  type ParentProps,
  Show,
} from 'solid-js';
import { useI18n } from '../i18n';
import { usePageSignal } from '../resources';
import { Icon, type IconName } from './icons';
import { useToast } from './toast';

const LoadingStatus = () => {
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

const LoadError = (props: { error: unknown; retry: () => void }) => {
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

export const AsyncBoundary = (props: ParentProps) => (
  <Errored
    fallback={(error, reset) => <LoadError error={error()} retry={reset} />}
  >
    <Loading fallback={<LoadingStatus />}>{props.children}</Loading>
  </Errored>
);

export const EmptyState = (props: { title: string; hint?: string }) => (
  <>
    <p
      class={
        props.hint
          ? 'px-6 pt-6 pb-2 text-center font-medium text-base-content'
          : 'p-6 text-center font-medium text-base-content/70'
      }
    >
      {props.title}
    </p>
    <Show when={props.hint}>
      <p class="px-4 text-center text-sm text-base-content/75">{props.hint}</p>
    </Show>
  </>
);

const copiedResetMs = 2000;

const useCopy = () => {
  const { t } = useI18n();
  const { show } = useToast();
  const signal = usePageSignal();
  const [copied, setCopied] = createSignal(false, { name: 'copied' });
  let reset: number | undefined;
  onCleanup(() => window.clearTimeout(reset));
  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      if (!signal.aborted) {
        show(() => t('copy.failed'), 'error');
      }

      return;
    }

    if (signal.aborted) return;

    show(() => t('copy.done'));
    setCopied(true);
    window.clearTimeout(reset);
    reset = window.setTimeout(() => setCopied(false), copiedResetMs);
  };

  return { copied, copy };
};

export const CopyButton = (props: {
  text: string;
  label: string;
  class?: string;
  icon?: IconName;
  showLabel?: boolean;
}) => {
  const { copied, copy } = useCopy();
  const icon = (): IconName => (copied() ? 'check' : (props.icon ?? 'copy'));

  return (
    <button
      type="button"
      class={props.class ?? 'btn btn-ghost btn-sm'}
      aria-label={props.label}
      title={props.showLabel ? undefined : props.label}
      onClick={() => void copy(props.text)}
    >
      <Icon name={icon()} class={copied() ? 'size-4 text-success' : 'size-4'} />
      <Show when={props.showLabel}>{props.label}</Show>
    </button>
  );
};
