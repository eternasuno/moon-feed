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
  never: 'text-base-content/70',
  running: 'text-info',
  queued: 'text-secondary',
  succeeded: 'text-success',
  failed: 'text-error',
} as const satisfies Record<RunState, string>;

// The lit part of the moon: new, crescent, half, full, and eclipsed.
const moonPhases = {
  never: '',
  queued: 'M8 2a6 6 0 0 1 0 12a8.5 8.5 0 0 0 0-12Z',
  running: 'M8 2a6 6 0 0 1 0 12Z',
  succeeded: 'M8 2a6 6 0 0 1 0 12a6 6 0 0 1 0-12Z',
  failed: 'M8 5a3 3 0 0 1 0 6a3 3 0 0 1 0-6Z',
} as const satisfies Record<RunState, string>;

const MoonPhase = (props: { status: RunState }) => (
  <svg
    viewBox="0 0 16 16"
    class={[
      'size-3.5 shrink-0',
      { 'motion-safe:animate-pulse': props.status === 'running' },
    ]}
    aria-hidden="true"
  >
    <circle
      cx="8"
      cy="8"
      r="6.25"
      fill="none"
      stroke="currentColor"
      stroke-width="1.5"
    />
    <path d={moonPhases[props.status]} fill="currentColor" />
  </svg>
);

/** A run outcome as a moon phase with its name. */
export const RunStatus = (props: { status: RunState }) => {
  const { t } = useI18n();

  return (
    <span
      class={[
        'inline-flex items-center gap-1.5 text-sm whitespace-nowrap',
        runTones[props.status],
      ]}
    >
      <MoonPhase status={props.status} />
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

/** A script's run status, followed by a paused mark when it is paused. */
export const ScriptStatus = (props: {
  script: ScriptSummary;
  showQueuedAt?: number;
}) => {
  const { t } = useI18n();

  return (
    <span class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <RunStatus status={scriptRunState(props.script, props.showQueuedAt)} />
      <Show when={props.script.status === 'paused'}>
        <span class="inline-flex items-center gap-1 text-sm whitespace-nowrap text-warning">
          <Icon name="pause" class="size-3.5" />
          {t('scripts.status.paused')}
        </span>
      </Show>
    </span>
  );
};
