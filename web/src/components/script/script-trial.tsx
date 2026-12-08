import { createSignal, For, Show } from 'solid-js';
import { trial } from '../../api/scripts';
import type { TrialRequest, TrialResult } from '../../api/types';
import { safeHttpUrl } from '../../format';
import { type MessageKey, useI18n } from '../../i18n';
import { usePageSignal } from '../../resources';
import { ErrorAlert } from '../feedback';
import { RelativeTime } from '../time';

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

const TrialResultDetails = (props: { result: TrialResult }) => {
  const { t } = useI18n();

  return (
    <>
      <p class="text-sm text-base-content/70" role="status">
        {t('script.elapsed', {
          ms: props.result.elapsed_ms,
        })}
      </p>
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
        {(feed) => <TrialItems items={feed().items} />}
      </Show>
      <Show when={props.result.xml}>
        {(xml) => (
          <details class="rounded-box border border-base-300 p-3">
            <summary class="cursor-pointer text-sm font-semibold">
              {t('script.xml')}
            </summary>
            <pre class="mt-3 max-h-80 overflow-auto rounded-field bg-base-200 p-3 text-xs">
              {xml()}
            </pre>
          </details>
        )}
      </Show>
      <ScriptLogs label="script.trialLogs" logs={props.result.logs} />
    </>
  );
};

type TrialItem = NonNullable<TrialResult['feed']>['items'][number];

const TrialItems = (props: { items: Array<TrialItem> }) => {
  const { t } = useI18n();

  return (
    <section class="grid gap-2">
      <h3 class="flex items-center gap-2 text-sm font-semibold">
        {t('script.items')}
        <span class="badge badge-ghost badge-sm tabular-nums">
          {props.items.length}
        </span>
      </h3>
      <Show
        when={props.items.length}
        fallback={
          <p class="text-sm text-base-content/70">{t('script.noItems')}</p>
        }
      >
        <ul class="divide-y divide-base-300">
          <For each={props.items}>{(item) => <TrialItemRow item={item} />}</For>
        </ul>
      </Show>
    </section>
  );
};

const TrialItemRow = (props: { item: TrialItem }) => (
  <li class="grid min-w-0 gap-2 py-3 text-sm wrap-anywhere">
    <h4 class="font-semibold">
      <Show when={safeHttpUrl(props.item.link)} fallback={props.item.title}>
        {(url) => (
          <a
            class="link link-primary"
            href={url()}
            target="_blank"
            rel="noreferrer"
          >
            {props.item.title}
          </a>
        )}
      </Show>
    </h4>
    <div class="text-xs text-base-content/70">
      <RelativeTime value={props.item.pub_date} />
    </div>
    <Show when={props.item.description}>
      {(description) => (
        // Trial descriptions are sanitized by the server using its RSS output policy.
        <div class="prose prose-sm max-w-none" innerHTML={description()} />
      )}
    </Show>
  </li>
);

export const ScriptLogs = (props: {
  label: MessageKey;
  logs: Array<string>;
}) => {
  const { t } = useI18n();

  return (
    <section class="grid min-w-0 gap-2">
      <h3 class="text-sm font-semibold">{t(props.label)}</h3>
      <Show
        when={props.logs.length}
        fallback={
          <p class="text-sm text-base-content/70">{t('script.noLogs')}</p>
        }
      >
        <pre class="max-h-80 overflow-auto rounded-box bg-base-200 p-3 text-xs whitespace-pre-wrap wrap-anywhere">
          {props.logs.join('\n')}
        </pre>
      </Show>
    </section>
  );
};
