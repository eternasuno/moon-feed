import { Show } from 'solid-js';
import type { ScriptDetail } from '../../api/types';
import { useI18n } from '../../i18n';
import { CopyButton } from '../feedback';
import { PageHeader } from '../page-header';
import { OutputLock, ScriptStatus } from '../status-badge';

type HeaderProps = {
  script: ScriptDetail | null;
  saving: boolean;
  blocked: boolean;
  dirty: boolean;
  onStatusChange: (script: ScriptDetail) => void;
};

export const ScriptHeader = (props: HeaderProps) => {
  const { t } = useI18n();

  return (
    <div class="grid min-w-0 gap-3">
      <PageHeader
        title={props.script?.name ?? t('scripts.new')}
        back={{ href: '/', label: t('script.back') }}
        meta={<HeaderMeta script={props.script} dirty={props.dirty} />}
        actions={<HeaderActions {...props} />}
      />
      <Show when={props.script}>
        {(script) => <OutputDetails script={script()} />}
      </Show>
    </div>
  );
};

const HeaderMeta = (props: { script: ScriptDetail | null; dirty: boolean }) => {
  const { t } = useI18n();

  return (
    <>
      <Show when={props.script}>
        {(script) => <ScriptStatus script={script()} />}
      </Show>
      <span aria-live="polite">
        <Show when={props.dirty}>
          <span class="badge badge-soft badge-warning badge-sm">
            {t('script.draft')}
          </span>
        </Show>
      </span>
    </>
  );
};

const HeaderActions = (props: HeaderProps) => {
  const { t } = useI18n();

  return (
    <>
      <Show when={props.script}>
        {(script) => (
          <button
            type="button"
            class="btn border-base-300 bg-base-100 hover:bg-base-200"
            disabled={props.blocked}
            onClick={() => props.onStatusChange(script())}
          >
            {t(script().status === 'paused' ? 'script.resume' : 'script.pause')}
          </button>
        )}
      </Show>
      <button
        type="submit"
        class="btn btn-primary min-w-24"
        disabled={props.blocked}
        aria-busy={props.saving ? 'true' : 'false'}
      >
        {t(props.saving ? 'script.saving' : 'script.save')}
      </button>
    </>
  );
};

const OutputDetails = (props: { script: ScriptDetail }) => {
  const { t } = useI18n();

  return (
    <>
      <div class="flex min-w-0 items-center gap-x-2 text-sm">
        <span class="shrink-0 text-base-content/70">
          {t('script.outputUrl')}
        </span>
        <span class="min-w-0 font-mono text-xs wrap-anywhere">
          {props.script.output_url}
        </span>
        <Show when={props.script.auth_required}>
          <OutputLock />
        </Show>
        <CopyButton
          class="btn btn-ghost btn-sm btn-square -my-1 shrink-0"
          text={props.script.output_url}
          icon="link"
          label={t('scripts.copyUrl', { name: props.script.name })}
        />
      </div>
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
