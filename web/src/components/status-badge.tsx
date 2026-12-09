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

type RunState = RunSummary['status'] | 'running' | 'never';

const runTones = {
  never: 'badge-ghost',
  running: 'badge-info',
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

const scriptRunState = (script: ScriptSummary): RunState =>
  script.state === 'running' ? 'running' : (script.last_run?.status ?? 'never');

/** A script's run badge, followed by a paused badge when it is paused. */
export const ScriptStatus = (props: { script: ScriptSummary }) => {
  const { t } = useI18n();

  return (
    <span class="flex flex-wrap items-center gap-2">
      <RunStatus status={scriptRunState(props.script)} />
      <Show when={props.script.status === 'paused'}>
        <span class="badge badge-soft badge-warning badge-sm">
          {t('scripts.status.paused')}
        </span>
      </Show>
    </span>
  );
};
