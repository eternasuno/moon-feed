import { createMemo, createSignal, For, Show } from 'solid-js';
import { getRun, listRuns } from '../../api/scripts';
import type { RunSummary } from '../../api/types';
import { formatDateTime } from '../../format';
import { useI18n } from '../../i18n';
import { withAbort } from '../../resources';
import { AsyncBoundary } from '../feedback';
import { ScriptStatus } from './script-header';
import { ScriptLogs } from './script-trial';

export const RunHistory = (props: { scriptId: string }) => {
  const { t } = useI18n();

  return (
    <section class="grid min-w-0 gap-3 rounded-box border border-base-300 bg-base-100 p-4">
      <h2 class="font-semibold">{t('script.history')}</h2>
      <AsyncBoundary>
        <RunList scriptId={props.scriptId} />
      </AsyncBoundary>
    </section>
  );
};

const RunList = (props: { scriptId: string }) => {
  const { t } = useI18n();
  const runs = createMemo(
    () => {
      const id = props.scriptId;

      return withAbort((signal) => listRuns(id, signal));
    },
    { name: 'run history' }
  );

  return (
    <Show
      when={runs().length}
      fallback={
        <p class="text-sm text-base-content/70">{t('script.noRuns')}</p>
      }
    >
      <ul class="grid gap-2" aria-label={t('script.history')}>
        <For each={runs()}>
          {(run) => <RunRow scriptId={props.scriptId} run={run} />}
        </For>
      </ul>
    </Show>
  );
};

const RunRow = (props: { scriptId: string; run: RunSummary }) => {
  const { t, locale } = useI18n();
  const [open, setOpen] = createSignal(false, { name: 'run logs open' });
  const seconds = () =>
    ((props.run.finished_at - props.run.started_at) / 1000).toLocaleString(
      locale(),
      { maximumFractionDigits: 1 }
    );

  return (
    <li class="rounded-box border border-base-300">
      <details onToggle={(event) => setOpen(event.currentTarget.open)}>
        <summary class="flex cursor-pointer flex-wrap items-center gap-x-4 gap-y-1 p-3 text-sm">
          <ScriptStatus status={props.run.status} />
          <time datetime={new Date(props.run.started_at).toISOString()}>
            {formatDateTime(props.run.started_at, locale())}
          </time>
          <span>{t('script.runDuration', { seconds: seconds() })}</span>
          <Show when={props.run.item_count !== null}>
            <span>
              {t('script.runItems', { count: props.run.item_count ?? 0 })}
            </span>
          </Show>
          <Show when={props.run.error}>
            {(error) => <span class="wrap-anywhere text-error">{error()}</span>}
          </Show>
        </summary>
        <Show when={open()}>
          <div class="border-t border-base-300 p-3">
            <AsyncBoundary>
              <RunLogs scriptId={props.scriptId} runId={props.run.id} />
            </AsyncBoundary>
          </div>
        </Show>
      </details>
    </li>
  );
};

const RunLogs = (props: { scriptId: string; runId: string }) => {
  const run = createMemo(
    () => {
      const { scriptId, runId } = props;

      return withAbort((signal) => getRun(scriptId, runId, signal));
    },
    { name: 'run logs' }
  );

  return <ScriptLogs label="script.runLogs" logs={run().logs} />;
};
