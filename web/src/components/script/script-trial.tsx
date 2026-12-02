import { createSignal, For, onCleanup, Show } from 'solid-js';
import { trial } from '../../api/scripts';
import type { TrialRequest, TrialResult } from '../../api/types';
import { formatDateTime, safeHttpUrl } from '../../format';
import { type MessageKey, useI18n } from '../../i18n';
import { ErrorAlert } from '../feedback';

type TrialItem = NonNullable<TrialResult['feed']>['items'][number];

const errorMessage = (error: unknown) =>
  error instanceof Error ? error.message : '';

export const useScriptTrial = (
  reportError: (code: string, message: string) => void
) => {
  const [pending, setPending] = createSignal(false, { name: 'trial pending' });
  const [result, setResult] = createSignal<TrialResult | null>(null, {
    name: 'trial result',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'trial request error',
  });
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const run = async (input: TrialRequest) => {
    setPending(true);
    setResult(null);
    setError(null);
    reportError(input.code, '');
    try {
      const outcome = await trial(input, controller.signal);
      if (controller.signal.aborted) return;

      setResult(outcome);
      reportError(input.code, outcome.error);
    } catch (failure) {
      if (controller.signal.aborted) return;

      setError(failure);
      reportError(input.code, errorMessage(failure));
    } finally {
      setPending(false);
    }
  };

  return { pending, result, error, run };
};

export const TrialOutput = (props: {
  result: TrialResult | null;
  error: unknown;
}) => (
  <>
    <Show when={props.error}>{(error) => <ErrorAlert error={error()} />}</Show>
    <Show when={props.result}>
      {(result) => <TrialSummary result={result()} />}
    </Show>
  </>
);

const TrialSummary = (props: { result: TrialResult }) => {
  const { t } = useI18n();

  return (
    <section class="grid min-w-0 gap-3 rounded-box border border-base-300 bg-base-100 p-4">
      <div class="flex flex-wrap items-baseline justify-between gap-2">
        <h2 class="font-semibold">{t('script.trialResult')}</h2>
        <p class="text-sm text-base-content/70">
          {t('script.elapsed', { ms: props.result.elapsed_ms })}
        </p>
      </div>
      <Show when={props.result.error}>
        <p
          role="alert"
          class="alert alert-error alert-soft whitespace-pre-wrap wrap-anywhere"
        >
          {props.result.error}
        </p>
      </Show>
      <Show when={props.result.feed}>
        {(feed) => <TrialItems items={feed().items} />}
      </Show>
      <Show when={props.result.xml}>
        <section class="grid min-w-0 gap-1">
          <h3 class="font-medium">{t('script.xml')}</h3>
          <pre class="max-h-72 overflow-auto rounded-box bg-base-200 p-3 text-sm">
            {props.result.xml}
          </pre>
        </section>
      </Show>
      <ScriptLogs label="script.trialLogs" logs={props.result.logs} />
    </section>
  );
};

const TrialItems = (props: { items: Array<TrialItem> }) => {
  const { t } = useI18n();

  return (
    <section class="grid gap-2">
      <h3 class="font-medium">{t('script.items')}</h3>
      <Show when={props.items.length} fallback={<p>{t('script.noItems')}</p>}>
        <ul class="grid gap-2">
          <For each={props.items}>{(item) => <TrialItemRow item={item} />}</For>
        </ul>
      </Show>
    </section>
  );
};

const descriptionPolicy = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'">`;

const TrialItemRow = (props: { item: TrialItem }) => {
  const { locale, t } = useI18n();

  return (
    <li class="grid min-w-0 gap-1 rounded-box border border-base-300 p-3 text-sm wrap-anywhere">
      <h4 class="font-medium">{props.item.title}</h4>
      <Show when={props.item.link}>
        <Show
          when={safeHttpUrl(props.item.link)}
          fallback={<span>{props.item.link}</span>}
        >
          {(url) => (
            <a
              class="link link-primary"
              href={url()}
              target="_blank"
              rel="noreferrer"
            >
              {props.item.link}
            </a>
          )}
        </Show>
      </Show>
      <time datetime={new Date(props.item.pub_date).toISOString()}>
        {formatDateTime(props.item.pub_date, locale())}
      </time>
      <Show when={props.item.description}>
        <iframe
          class="h-36 w-full rounded-field bg-white"
          title={t('script.preview')}
          sandbox=""
          srcdoc={descriptionPolicy + props.item.description}
        />
      </Show>
    </li>
  );
};

export const ScriptLogs = (props: {
  label: MessageKey;
  logs: Array<string>;
}) => {
  const { t } = useI18n();

  return (
    <section class="grid min-w-0 gap-1">
      <h3 class="font-medium">{t(props.label)}</h3>
      <Show
        when={props.logs.length}
        fallback={
          <p class="text-sm text-base-content/70">{t('script.noLogs')}</p>
        }
      >
        <pre class="max-h-56 overflow-auto rounded-box bg-base-200 p-3 text-sm whitespace-pre-wrap wrap-anywhere">
          {props.logs.join('\n')}
        </pre>
      </Show>
    </section>
  );
};
