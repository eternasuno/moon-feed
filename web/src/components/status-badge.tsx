import { Show } from 'solid-js';
import type { RunSummary, ScriptSummary } from '../api/types';
import { useI18n } from '../i18n';
import { Icon } from './icons';

export const OutputLock = () => {
  const { t } = useI18n();

  return (
    <span
      role="img"
      aria-label={t('script.authRequired')}
      title={t('script.authRequired')}
      class="shrink-0 text-base-content/70"
    >
      <Icon name="lock" />
    </span>
  );
};

type RunState = RunSummary['status'] | 'running' | 'queued' | 'never';

const runTones = {
  never: 'badge-ghost',
  running: 'badge-info',
  queued: 'badge-secondary',
  succeeded: 'badge-success',
  failed: 'badge-error',
} as const satisfies Record<RunState, string>;

/** The badge for a run outcome; used wherever a run status appears. */
export const RunStatus = (props: { status: RunState }) => {
  const { t } = useI18n();

  return (
    <span class={['badge badge-soft badge-sm', runTones[props.status]]}>
      {t(`scripts.status.${props.status}`)}
    </span>
  );
};

/** Whether an active idle script is due at `now` but not yet claimed. */
export const isQueued = (script: ScriptSummary, now: number) =>
  script.state === 'idle' &&
  script.status === 'active' &&
  script.next_run_at !== null &&
  script.next_run_at <= now;

const scriptRunState = (script: ScriptSummary, queuedAt?: number): RunState => {
  if (script.state === 'running') return 'running';
  if (queuedAt !== undefined && isQueued(script, queuedAt)) return 'queued';

  return script.last_run?.status ?? 'never';
};

/** A script's run badge, followed by a paused badge when it is paused. */
export const ScriptStatus = (props: {
  script: ScriptSummary;
  showQueuedAt?: number;
}) => {
  const { t } = useI18n();

  return (
    <span class="flex flex-wrap items-center gap-2">
      <RunStatus status={scriptRunState(props.script, props.showQueuedAt)} />
      <Show when={props.script.status === 'paused'}>
        <span class="badge badge-soft badge-warning badge-sm">
          {t('scripts.status.paused')}
        </span>
      </Show>
    </span>
  );
};
