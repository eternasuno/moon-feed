import { createSignal, Show } from 'solid-js';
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

export const useScriptTrial = (
  reportError: (input: TrialRequest, error: unknown) => boolean
) => {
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
    reportError(input, '');
    try {
      const outcome = await trial(input, signal);
      signal.throwIfAborted();

      setResult(outcome);
      reportError(input, outcome.error);
    } catch (failure) {
      if (signal.aborted) return;

      if (!reportError(input, failure)) setError(failure);
    } finally {
      setPending(false);
    }
  };

  return { pending, result, error, run };
};

export const TrialOutput = (props: {
  result: TrialResult | null;
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <Show when={props.error || props.result}>
      <section class="grid min-w-0 gap-4 rounded-box border border-base-300 bg-base-100 p-4 sm:p-5">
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
