import { useLocation } from '@solidjs/router';
import { createSignal, createUniqueId, onSettled, Show } from 'solid-js';
import type { ScriptDetail } from '../../api/types';
import { useI18n } from '../../i18n';
import { CopyButton, ErrorAlert } from '../feedback';
import { FieldError, fieldError } from '../form-fields';
import { Icon } from '../icons';
import { OutputLock, ScriptStatus } from '../status-badge';
import type { Workspace } from './use-workspace';

type HeaderProps = { workspace: Workspace };

export const ScriptHeader = (props: HeaderProps) => {
  const { t } = useI18n();
  const { saved, dirty, errors } = props.workspace;
  const formError = () =>
    fieldError(errors.saveError(), 'code') ? null : errors.saveError();

  return (
    <header class="grid min-w-0 gap-3">
      <a
        href="/"
        class="link link-hover flex w-fit items-center gap-1 text-sm text-base-content/70"
      >
        <Icon name="arrowLeft" />
        {t('script.back')}
      </a>
      <div class="flex min-w-0 flex-wrap items-center gap-3">
        <ScriptName {...props} />
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <ScriptStatus script={saved()} />
          <span aria-live="polite">
            <Show when={dirty()}>
              <span class="badge badge-soft badge-warning badge-sm">
                {t('script.draft')}
              </span>
            </Show>
          </span>
        </div>
        <HeaderActions workspace={props.workspace} />
      </div>
      <Show when={formError()}>
        {(error) => (
          <div data-save-error tabindex={-1}>
            <ErrorAlert error={error()} />
          </div>
        )}
      </Show>
      <OutputDetails script={saved()} />
      <Show when={saved().status === 'paused'}>
        <PausedNotice workspace={props.workspace} />
      </Show>
    </header>
  );
};

const ScriptName = (props: HeaderProps) => {
  const { t } = useI18n();
  const location = useLocation<{ focusName?: boolean }>();
  const id = createUniqueId();
  const error = () => fieldError(props.workspace.errors.fieldError(), 'name');
  const [name, setName] = createSignal(() => props.workspace.saved().name, {
    name: 'script name input',
  });
  let input: HTMLInputElement | undefined;
  onSettled(() => {
    if (location.state?.focusName) {
      input?.focus();
      input?.select();
    }
  });

  return (
    <div class="grid min-w-0 grow basis-full gap-1 sm:basis-60">
      <h1 class="min-w-0 text-2xl font-semibold tracking-tight">
        <input
          ref={input}
          class="w-full min-w-0 rounded-field bg-transparent hover:bg-base-200 focus:outline-2 focus:outline-primary aria-invalid:outline-error"
          name="name"
          aria-label={t('script.name')}
          aria-invalid={error() ? 'true' : undefined}
          aria-describedby={error() ? id : undefined}
          value={name()}
          onInput={(event) => setName(event.currentTarget.value)}
          disabled={props.workspace.blocked()}
          pattern={'.*\\S.*'}
          required
        />
      </h1>
      <FieldError id={id} error={error()} />
    </div>
  );
};

const HeaderActions = (props: HeaderProps) => {
  const { t } = useI18n();
  const { blocked, editor, mutation, openSettings } = props.workspace;

  return (
    <div class="ms-auto flex items-center gap-2">
      <button
        type="button"
        class="btn"
        aria-haspopup="dialog"
        disabled={blocked()}
        onClick={(event) => openSettings(event.currentTarget)}
      >
        {t('nav.settings')}
      </button>
      <button
        type="submit"
        class="btn btn-primary min-w-24"
        disabled={blocked() || !editor.editor()}
        aria-busy={mutation.saving() ? 'true' : 'false'}
      >
        {t(mutation.saving() ? 'script.saving' : 'script.save')}
      </button>
    </div>
  );
};

const PausedNotice = (props: HeaderProps) => {
  const { t } = useI18n();

  return (
    <div class="alert alert-info alert-soft flex flex-wrap justify-between">
      <span>{t('script.pausedNotice')}</span>
      <button
        type="button"
        class="btn btn-sm"
        aria-haspopup="dialog"
        disabled={props.workspace.blocked()}
        onClick={(event) =>
          props.workspace.openSettings(event.currentTarget, 'status')
        }
      >
        {t('script.openSettings')}
      </button>
    </div>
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
