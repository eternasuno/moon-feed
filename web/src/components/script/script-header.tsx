import { Show } from 'solid-js';
import type { RunSummary, ScriptDetail, ScriptSummary } from '../../api/types';
import { useI18n } from '../../i18n';
import { CopyButton } from '../feedback';

const statusClasses = {
  never: 'badge-neutral',
  running: 'badge-info',
  succeeded: 'badge-success',
  failed: 'badge-error',
};

export const RunStatus = (props: {
  status: RunSummary['status'] | 'running' | 'never';
}) => {
  const { t } = useI18n();

  return (
    <span class={['badge badge-soft', statusClasses[props.status]]}>
      {t(`scripts.status.${props.status}`)}
    </span>
  );
};

export const ScriptStatus = (props: { script: ScriptSummary }) => {
  const { t } = useI18n();
  const lastStatus = () => props.script.last_run?.status ?? 'never';

  return (
    <>
      <RunStatus
        status={props.script.state === 'running' ? 'running' : lastStatus()}
      />
      <Show when={props.script.status === 'paused'}>
        <span class="badge badge-soft badge-warning">
          {t('scripts.status.paused')}
        </span>
      </Show>
    </>
  );
};

type HeaderProps = {
  script: ScriptDetail | null;
  saving: boolean;
  blocked: boolean;
  onStatusChange: (script: ScriptDetail) => void;
};

export const ScriptHeader = (props: HeaderProps) => {
  const { t } = useI18n();

  return (
    <header class="grid min-w-0 gap-4">
      <a href="/" class="link link-hover w-fit text-sm">
        <span aria-hidden="true">← </span>
        {t('script.back')}
      </a>
      <div class="flex flex-wrap items-center justify-between gap-4">
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <h1 class="text-2xl font-semibold wrap-anywhere">
            {props.script?.name ?? t('scripts.new')}
          </h1>
          <Show when={props.script}>
            {(script) => <ScriptStatus script={script()} />}
          </Show>
        </div>
        <HeaderActions {...props} />
      </div>
      <Show when={props.script}>
        {(script) => <OutputDetails script={script()} />}
      </Show>
    </header>
  );
};

const HeaderActions = (props: HeaderProps) => {
  const { t } = useI18n();

  return (
    <div class="flex flex-wrap items-center gap-2">
      <Show when={props.script}>
        {(script) => (
          <button
            type="button"
            class="btn btn-outline btn-sm"
            disabled={props.blocked}
            onClick={() => props.onStatusChange(script())}
          >
            {t(script().status === 'paused' ? 'script.resume' : 'script.pause')}
          </button>
        )}
      </Show>
      <button
        type="submit"
        class="btn btn-primary btn-sm min-w-24"
        disabled={props.blocked}
        aria-busy={props.saving ? 'true' : 'false'}
      >
        {t(props.saving ? 'script.saving' : 'script.save')}
      </button>
    </div>
  );
};

const OutputDetails = (props: { script: ScriptDetail }) => {
  const { t } = useI18n();

  return (
    <>
      <Show when={props.script.output_url}>
        {(url) => (
          <div class="flex min-w-0 items-start gap-2 rounded-box bg-base-200 px-3 py-2">
            <div class="grid min-w-0 grow gap-1">
              <span class="text-xs font-semibold">{t('script.outputUrl')}</span>
              <span class="font-mono text-xs wrap-anywhere">{url()}</span>
            </div>
            <CopyButton
              text={url()}
              label={t('scripts.copyUrl', { name: props.script.name })}
            />
          </div>
        )}
      </Show>
      <Show when={props.script.last_run?.error}>
        {(error) => (
          <div class="alert alert-error alert-soft block wrap-anywhere">
            <p class="font-semibold">{t('scripts.lastError')}</p>
            <p class="whitespace-pre-wrap">{error()}</p>
          </div>
        )}
      </Show>
    </>
  );
};
