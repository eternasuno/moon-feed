import { createSignal, For, onCleanup, Show } from 'solid-js';
import { useI18n } from '../../i18n';
import { getTrialSamples, runTrial } from '../../script-api';
import { type TrialResult, TrialResultCard } from './trial-result';

type TrialProgress =
  | { status: 'idle' | 'sampling' | 'empty' }
  | { status: 'running'; current: number; total: number }
  | { status: 'sampleError'; error: unknown };

type TrialProps = {
  feedId: string;
  ready: boolean;
  readCode: () => string | undefined;
};

const useTrial = (props: TrialProps) => {
  const [results, setResults] = createSignal<Array<TrialResult>>([], {
    name: 'script trial results',
  });
  const [progress, setProgress] = createSignal<TrialProgress>(
    { status: 'idle' },
    { name: 'script trial progress' }
  );
  let active: AbortController | undefined;
  onCleanup(() => active?.abort());

  const runSamples = async (
    feedId: string,
    code: string,
    samples: Array<TrialResult['item']>,
    signal: AbortSignal
  ) => {
    for (const [index, item] of samples.entries()) {
      setProgress({
        status: 'running',
        current: index + 1,
        total: samples.length,
      });
      const result = await runSample(feedId, code, item, signal);
      if (signal.aborted) return;

      setResults((previous) => [...previous, result]);
    }

    setProgress({ status: samples.length > 0 ? 'idle' : 'empty' });
  };

  const start = async () => {
    const code = props.readCode();
    if (code === undefined) return;

    const feedId = props.feedId;
    active?.abort();
    const controller = new AbortController();
    const { signal } = controller;
    active = controller;
    setResults([]);
    setProgress({ status: 'sampling' });
    try {
      const { items } = await getTrialSamples(feedId, signal);
      signal.throwIfAborted();
      await runSamples(feedId, code, items.slice(0, 3), signal);
    } catch (error) {
      if (!signal.aborted) setProgress({ status: 'sampleError', error });
    }
  };

  return { progress, results, start };
};

const runSample = async (
  feedId: string,
  code: string,
  item: TrialResult['item'],
  signal: AbortSignal
): Promise<TrialResult> => {
  try {
    const outcome = await runTrial(feedId, code, item, signal);

    return { item, outcome };
  } catch (error) {
    return { item, requestError: error };
  }
};

export const ScriptTrial = (props: TrialProps) => {
  const { t } = useI18n();
  const trial = useTrial(props);
  const inProgress = () => {
    const { status } = trial.progress();

    return status === 'sampling' || status === 'running';
  };

  return (
    <section class="grid min-w-0 gap-3">
      <div class="flex flex-wrap items-center gap-3">
        <button
          type="button"
          class="btn btn-secondary"
          disabled={!props.ready}
          onClick={() => void trial.start()}
        >
          {inProgress() ? t('script.trialRestart') : t('script.trial')}
        </button>
        <TrialProgressMessage progress={trial.progress()} />
      </div>
      <Show when={trial.results().length > 0}>
        <div class="grid min-w-0 gap-2 sm:grid-cols-3">
          <For each={trial.results()}>
            {(result, index) => (
              <TrialResultCard result={result} number={index() + 1} />
            )}
          </For>
        </div>
      </Show>
    </section>
  );
};

const TrialProgressMessage = (props: { progress: TrialProgress }) => {
  const { t, translateError } = useI18n();
  const progressText = () => {
    const progress = props.progress;
    switch (progress.status) {
      case 'sampling':
        return t('script.loadingSamples');
      case 'running':
        return t('script.running', {
          current: progress.current,
          total: progress.total,
        });
      case 'empty':
        return t('script.noSamples');
      default:
        return '';
    }
  };
  const failure = () =>
    props.progress.status === 'sampleError' ? props.progress : undefined;

  return (
    <>
      <span class="text-sm" role="status">
        {progressText()}
      </span>
      <Show when={failure()}>
        {(result) => (
          <p class="alert alert-error wrap-anywhere" role="alert">
            {t('script.samplesFailed', {
              detail: translateError(result().error),
            })}
          </p>
        )}
      </Show>
    </>
  );
};
