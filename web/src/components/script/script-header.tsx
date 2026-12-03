import { Show } from 'solid-js';
import type { RunSummary, ScriptDetail, ScriptSummary } from '../../api/types';
import { useI18n } from '../../i18n';
import { CopyButton, ErrorAlert } from '../feedback';
import { PageHeader } from '../page-header';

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
  const outcome = () =>
    props.script.state === 'running'
      ? 'running'
      : (props.script.last_run?.status ?? 'never');

  return (
    <>
      <RunStatus status={outcome()} />
      <Show when={props.script.status === 'paused'}>
        <span class="badge badge-soft badge-warning">
          {t('scripts.status.paused')}
        </span>
      </Show>
    </>
  );
};

export const ScriptHeader = (props: {
  script: ScriptDetail | null;
  saving: boolean;
  error: unknown;
  onStatusChange: (script: ScriptDetail) => void;
}) => {
  const { t } = useI18n();

  return (
    <div>
      <PageHeader
        title={props.script?.name ?? t('scripts.new')}
        action={
          <Show when={props.script}>
            {(script) => (
              <div class="flex flex-wrap items-center gap-2">
                <ScriptStatus script={script()} />
                <button
                  type="button"
                  class="btn"
                  disabled={props.saving}
                  onClick={() => props.onStatusChange(script())}
                >
                  {t(
                    script().status === 'paused'
                      ? 'script.resume'
                      : 'script.pause'
                  )}
                </button>
              </div>
            )}
          </Show>
        }
      />
      <Show when={props.error}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
      <Show when={props.script}>
        {(script) => <OutputDetails script={script()} />}
      </Show>
    </div>
  );
};

const OutputDetails = (props: { script: ScriptDetail }) => {
  const { t } = useI18n();

  return (
    <dl class="grid gap-2 text-sm">
      <Show when={props.script.output_url}>
        {(url) => (
          <div>
            <dt class="text-base-content/70">{t('script.outputUrl')}</dt>
            <dd class="flex items-center gap-2 wrap-anywhere">
              <code>{url()}</code>
              <CopyButton
                text={url()}
                label={t('scripts.copyUrl', { name: props.script.name })}
              />
            </dd>
          </div>
        )}
      </Show>
      <Show when={props.script.last_run?.error}>
        {(error) => (
          <div>
            <dt class="text-base-content/70">{t('scripts.lastError')}</dt>
            <dd class="whitespace-pre-wrap wrap-anywhere text-error">
              {error()}
            </dd>
          </div>
        )}
      </Show>
    </dl>
  );
};
