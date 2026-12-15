import { Show } from 'solid-js';
import type { ScriptSummary } from '../api/types';
import { CopyButton } from '../components/feedback';
import { Icon, type IconName } from '../components/icons';
import { isQueued, OutputLock, ScriptStatus } from '../components/status-badge';
import { RelativeTime } from '../components/time';
import { useI18n } from '../i18n';
import type { RunActions } from './home-actions';
import type { ScriptCreation } from './home-create';

type RowProps = { script: ScriptSummary; actions: RunActions; now: number };

export const ActionIcon = (props: { name: IconName; pending: boolean }) => (
  <span class="grid place-items-center" aria-hidden="true">
    <span class={['col-start-1 row-start-1', { invisible: props.pending }]}>
      <Icon name={props.name} />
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
        <ActionIcon name="play" pending={pending()} />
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

const DuplicateButton = (props: {
  script: ScriptSummary;
  creation: ScriptCreation;
}) => {
  const { t } = useI18n();
  const label = () => t('scripts.duplicate', { name: props.script.name });
  const pending = () => props.creation.pending() === props.script.id;

  return (
    <span class="relative z-10 -my-1 inline-flex">
      <button
        type="button"
        class="btn btn-ghost btn-sm btn-square"
        aria-label={label()}
        title={label()}
        disabled={props.creation.pending() !== null}
        aria-busy={pending() ? 'true' : undefined}
        onClick={() => props.creation.duplicate(props.script.id)}
      >
        <ActionIcon name="duplicate" pending={pending()} />
      </button>
    </span>
  );
};

export const ScriptRow = (props: RowProps & { creation: ScriptCreation }) => {
  const { t } = useI18n();

  return (
    <li class="relative min-w-0 px-4 py-3 transition-colors hover:bg-base-200/60 sm:px-5">
      <div class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2 @lg:flex @lg:items-start @lg:justify-between">
        <div class="contents min-w-0 flex-wrap items-center gap-x-3 gap-y-2 @lg:flex">
          <a
            class="col-span-full font-semibold wrap-anywhere after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-primary"
            href={`/scripts/${encodeURIComponent(props.script.id)}`}
          >
            {props.script.name}
          </a>
          <div class="flex min-w-0 flex-wrap items-center gap-2 @lg:contents">
            <ScriptStatus script={props.script} showQueuedAt={props.now} />
          </div>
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
          <DuplicateButton script={props.script} creation={props.creation} />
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
      <dl class="mt-1 flex min-w-0 flex-wrap gap-x-6 gap-y-1 text-sm">
        <div class="flex flex-wrap gap-x-2">
          <dt class="text-base-content/70">{t('scripts.lastRun')}</dt>
          <dd>
            <RelativeTime value={lastRun()} />
          </dd>
        </div>
        <div class="flex flex-wrap gap-x-2">
          <dt class="text-base-content/70">{t('scripts.lastSuccess')}</dt>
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
