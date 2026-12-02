import { Show } from 'solid-js';
import type { ScriptDetail, ScriptSummary } from '../../api/types';
import { useI18n } from '../../i18n';
import { CopyButton } from '../feedback';
import { PageHeader } from '../page-header';

const statusClasses = {
  never: 'badge-neutral',
  running: 'badge-info',
  succeeded: 'badge-success',
  failed: 'badge-error',
} satisfies Record<ScriptSummary['status'], string>;

export const ScriptStatus = (props: { status: ScriptSummary['status'] }) => {
  const { t } = useI18n();

  return (
    <span class={['badge badge-soft', statusClasses[props.status]]}>
      {t(`scripts.status.${props.status}`)}
    </span>
  );
};

export const ScriptHeader = (props: { script: ScriptDetail | null }) => {
  const { t } = useI18n();

  return (
    <div>
      <PageHeader
        title={props.script?.name ?? t('scripts.new')}
        action={
          <Show when={props.script}>
            {(script) => <ScriptStatus status={script().status} />}
          </Show>
        }
      />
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
      <Show when={props.script.last_error}>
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
