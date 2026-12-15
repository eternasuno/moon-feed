import { createSignal, Show } from 'solid-js';
import { ApiError } from '../../api/client';
import { trial } from '../../api/scripts';
import type { TrialRequest, TrialResult } from '../../api/types';
import { useI18n } from '../../i18n';
import { usePageSignal } from '../../resources';
import { ErrorAlert } from '../feedback';
import { Icon } from '../icons';
import { RunStatus } from '../status-badge';
import { RelativeTime } from '../time';
import { ScriptLogs } from './script-logs';
import { TrialItems, TrialResultLink } from './trial-items';

type ErrorTarget = 'field' | 'marked' | 'deleted' | undefined;

export const withEditedNote = (error: unknown, note: string) => {
  const message = error instanceof Error ? error.message : String(error);
  const detail = `${message} ${note}`;
  if (error instanceof ApiError)
    return new ApiError(error.code, detail, error.status, error.field);
  return new ApiError('detail', detail, 0);
};

export const useScriptTrial = (
  reportError: (input: TrialRequest, error: unknown) => ErrorTarget
) => {
  const { t } = useI18n();
  const [target, setTarget] = createSignal<ErrorTarget>(undefined);
  const [pending, setPending] = createSignal(false, { name: 'trial pending' });
  const [result, setResult] = createSignal<TrialResult | null>(null, {
    name: 'trial result',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'trial request error',
  });
  const signal = usePageSignal();
  const run = async (input: TrialRequest) => {
    setPending(true);
    setResult(null);
    setError(null);
    setTarget(undefined);
    try {
      const outcome = await trial(input, signal);
      signal.throwIfAborted();

      if (outcome.error) setTarget(reportError(input, outcome.error));
      setResult(outcome);
    } catch (failure) {
      if (signal.aborted) return;

      setTarget(reportError(input, failure));
      setError(failure);
    } finally {
      setPending(false);
    }
  };

  return {
    pending,
    run,
    marked: () => target() === 'marked',
    error: () => {
      if (target() === 'field') return null;
      return target() === 'deleted' && error()
        ? withEditedNote(error(), t('script.lineEdited'))
        : error();
    },
    result: () => {
      const value = result();
      if (!value || target() !== 'deleted') return value;
      return { ...value, error: `${value.error} ${t('script.lineEdited')}` };
    },
  };
};

export const TrialOutput = (props: {
  result: TrialResult | null;
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <Show when={props.error || props.result}>
      <section class="grid min-w-0 gap-4">
        <h2 class="font-semibold">{t('script.trialResult')}</h2>
        <Show when={props.error}>
          {(error) => <ErrorAlert error={error()} />}
        </Show>
        <Show when={props.result}>
          {(result) => <TrialResultDetails result={result()} />}
        </Show>
      </section>
    </Show>
  );
};

const TrialResultDetails = (props: { result: TrialResult }) => (
  <>
    <TrialStatusLine result={props.result} />
    <Show when={props.result.error}>
      {(error) => (
        <p
          role="alert"
          class="alert alert-error alert-soft whitespace-pre-wrap wrap-anywhere"
        >
          {error()}
        </p>
      )}
    </Show>
    <Show when={props.result.feed}>
      {(feed) => (
        <>
          <TrialFeedMeta feed={feed()} />
          <TrialItems items={feed().items} />
        </>
      )}
    </Show>
    <ScriptLogs label="script.trialLogs" logs={props.result.logs} />
  </>
);

const TrialStatusLine = (props: { result: TrialResult }) => {
  const { t } = useI18n();

  return (
    <p
      role="status"
      class="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-base-content/70"
    >
      <RunStatus status={props.result.ok ? 'succeeded' : 'failed'} />
      <Show when={props.result.feed}>
        {(feed) => (
          <>
            <span aria-hidden="true">·</span>
            <span>{t('script.runItems', { count: feed().items.length })}</span>
          </>
        )}
      </Show>
      <span aria-hidden="true">·</span>
      <span>{t('script.elapsed', { ms: props.result.elapsed_ms })}</span>
    </p>
  );
};

type TrialFeed = NonNullable<TrialResult['feed']>;

const TrialFeedMeta = (props: { feed: TrialFeed }) => {
  const { t } = useI18n();
  const latestItemDate = () =>
    props.feed.items.reduce(
      (latest, item) => Math.max(latest, item.pub_date),
      -Infinity
    );

  return (
    <section class="grid min-w-0 gap-1.5 rounded-box bg-base-200/60 p-4 text-sm wrap-anywhere">
      <h3 class="flex items-center gap-2 text-base font-semibold">
        <Icon name="rss" class="size-4 shrink-0 text-primary" />
        {props.feed.title || t('script.untitled')}
      </h3>
      <Show when={props.feed.link}>
        <TrialResultLink link={props.feed.link} class="w-fit" />
      </Show>
      <Show when={props.feed.description}>
        <p class="leading-relaxed whitespace-pre-wrap text-base-content/70">
          {props.feed.description}
        </p>
      </Show>
      <Show when={props.feed.items.length}>
        <p class="mt-1 text-xs text-base-content/60">
          <span>{t('script.latestItem')}</span>{' '}
          <RelativeTime value={latestItemDate()} />
        </p>
      </Show>
    </section>
  );
};
