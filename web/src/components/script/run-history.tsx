import { createMemo, createSignal, For, Show } from 'solid-js';
import { getRun, listRuns } from '../../api/scripts';
import type { RunSummary } from '../../api/types';
import { useI18n } from '../../i18n';
import { withAbort } from '../../resources';
import { AsyncBoundary } from '../feedback';
import { RunStatus } from '../status-badge';
import { RelativeTime } from '../time';
import { ScriptLogs } from './script-trial';

export const RunHistory = (props: { scriptId: string }) => (
  <AsyncBoundary>
    <RunList scriptId={props.scriptId} />
  </AsyncBoundary>
);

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
        <p class="rounded-box border border-dashed border-base-300 bg-base-100 p-6 text-center text-sm text-base-content/70">
          {t('script.noRuns')}
        </p>
      }
    >
      <ul
        class="divide-y divide-base-300 rounded-box border border-base-300 bg-base-100"
        aria-label={t('script.history')}
      >
        <For each={runs()}>
          {(run) => <RunRow scriptId={props.scriptId} run={run} />}
        </For>
      </ul>
    </Show>
  );
};

const RunRow = (props: { scriptId: string; run: RunSummary }) => {
  const [open, setOpen] = createSignal(false, {
    name: 'scheduled run logs open',
  });

  return (
    <li>
      <details onToggle={(event) => setOpen(event.currentTarget.open)}>
        <summary class="cursor-pointer px-4 py-3 text-sm">
          <RunSnapshot run={props.run} />
        </summary>
        <Show when={open()}>
          <div class="px-4 pb-4">
            <AsyncBoundary>
              <RunLogs scriptId={props.scriptId} runId={props.run.id} />
            </AsyncBoundary>
          </div>
        </Show>
      </details>
    </li>
  );
};

const RunSnapshot = (props: { run: RunSummary }) => {
  const { t, locale } = useI18n();
  const seconds = () =>
    ((props.run.finished_at - props.run.started_at) / 1000).toLocaleString(
      locale(),
      { maximumFractionDigits: 2 }
    );

  return (
    <>
      <span class="ml-2 inline-flex flex-wrap items-center gap-x-3 gap-y-1">
        <RunStatus status={props.run.status} />
        <RelativeTime value={props.run.started_at} />
        <span class="text-base-content/70">
          {t('script.runDuration', { seconds: seconds() })}
        </span>
        <Show when={props.run.item_count != null}>
          <span>
            {t('script.runItems', {
              count: (props.run.item_count ?? 0).toLocaleString(locale()),
            })}
          </span>
        </Show>
      </span>
      <Show when={props.run.error}>
        {(error) => (
          <span class="mt-1 block text-error wrap-anywhere">{error()}</span>
        )}
      </Show>
    </>
  );
};

const RunLogs = (props: { scriptId: string; runId: string }) => {
  const run = createMemo(
    () => {
      const scriptId = props.scriptId;
      const runId = props.runId;

      return withAbort((signal) => getRun(scriptId, runId, signal));
    },
    { name: 'scheduled run logs' }
  );

  return <ScriptLogs label="script.runLogs" logs={run().logs} />;
};
