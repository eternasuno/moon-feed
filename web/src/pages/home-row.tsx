import { Show } from 'solid-js';
import type { ScriptSummary } from '../api/types';
import { CopyButton } from '../components/feedback';
import { Icon } from '../components/icons';
import { isQueued, OutputLock, ScriptStatus } from '../components/status-badge';
import { RelativeTime } from '../components/time';
import { useI18n } from '../i18n';
import type { RunActions } from './home-actions';

type RowProps = { script: ScriptSummary; actions: RunActions; now: number };

const RunIcon = (props: { pending: boolean }) => (
  <span class="grid place-items-center" aria-hidden="true">
    <span class={['col-start-1 row-start-1', { invisible: props.pending }]}>
      <Icon name="play" />
    </span>
    <span
      class={[
        'col-start-1 row-start-1 loading loading-spinner loading-xs',
        { invisible: !props.pending },
      ]}
    />
  </span>
);

const RunButton = (props: RowProps) => {
  const { t } = useI18n();
  const label = () => t('scripts.runNow', { name: props.script.name });
  const pending = () => props.actions.pending().has(props.script.id);
  const reasonId = () => `run-reason-${props.script.id}`;
  const reason = () => {
    if (props.script.status === 'paused') return t('scripts.runPaused');
    if (props.script.state === 'running') return t('scripts.runRunning');
    if (isQueued(props.script, props.now)) return t('scripts.runAlreadyQueued');

    return undefined;
  };

  return (
    <span class="relative z-10 -my-1 inline-flex" title={reason() ?? label()}>
      <button
        type="button"
        class="btn btn-ghost btn-sm btn-square disabled:text-base-content/40"
        aria-label={label()}
        aria-describedby={reason() ? reasonId() : undefined}
        disabled={pending() || Boolean(reason())}
        aria-busy={pending() ? 'true' : undefined}
        onClick={() => props.actions.run(props.script.id)}
      >
        <RunIcon pending={pending()} />
      </button>
      <Show when={reason()}>
        {(text) => (
          <span id={reasonId()} class="sr-only">
            {text()}
          </span>
        )}
      </Show>
    </span>
  );
};

export const ScriptRow = (props: RowProps) => {
  const { t } = useI18n();

  return (
    <li class="relative min-w-0 rounded-box border border-base-300 bg-base-100 px-4 py-3 transition-colors hover:border-primary/40 hover:bg-primary/5">
      <div class="flex items-start justify-between gap-3">
        <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2">
          <a
            class="font-semibold wrap-anywhere after:absolute after:inset-0 after:rounded-box focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:outline-primary"
            href={`/scripts/${encodeURIComponent(props.script.id)}`}
          >
            {props.script.name}
          </a>
          <ScriptStatus script={props.script} showQueuedAt={props.now} />
        </div>
        <div class="flex items-center gap-2">
          <Show when={props.script.auth_required}>
            <OutputLock />
          </Show>
          <RunButton
            script={props.script}
            actions={props.actions}
            now={props.now}
          />
          <a
            class="btn btn-ghost btn-sm btn-square relative z-10 -my-1"
            href={`/scripts/new?from=${encodeURIComponent(props.script.id)}`}
            aria-label={t('scripts.duplicate', { name: props.script.name })}
            title={t('scripts.duplicate', { name: props.script.name })}
          >
            <Icon name="duplicate" />
          </a>
          <CopyButton
            class="btn btn-ghost btn-sm btn-square relative z-10 -my-1"
            text={props.script.output_url}
            icon="link"
            label={t('scripts.copyUrl', { name: props.script.name })}
          />
        </div>
      </div>
      <RunDetails script={props.script} />
    </li>
  );
};

const RunDetails = (props: { script: ScriptSummary }) => {
  const { t } = useI18n();
  const lastRun = () =>
    props.script.state === 'running'
      ? props.script.started_at
      : (props.script.last_run?.started_at ?? null);

  return (
    <Show when={lastRun() !== null}>
      <dl class="mt-2 flex min-w-0 flex-wrap gap-x-6 gap-y-1 text-sm">
        <div class="flex flex-wrap gap-x-2">
          <dt class="text-base-content/60">{t('scripts.lastRun')}</dt>
          <dd>
            <RelativeTime value={lastRun()} />
          </dd>
        </div>
        <div class="flex flex-wrap gap-x-2">
          <dt class="text-base-content/60">{t('scripts.lastSuccess')}</dt>
          <dd>
            <RelativeTime value={props.script.last_success_at} />
          </dd>
        </div>
        <Show when={props.script.last_run?.error}>
          {(error) => (
            <div class="w-full wrap-anywhere text-error">
              <dt class="inline font-medium">{t('scripts.lastError')}</dt>{' '}
              <dd class="inline">{error()}</dd>
            </div>
          )}
        </Show>
      </dl>
    </Show>
  );
};
