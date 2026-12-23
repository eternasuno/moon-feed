import { useLocation } from '@solidjs/router';
import {
  createEffect,
  createSignal,
  createUniqueId,
  onSettled,
  Show,
} from 'solid-js';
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
    <header class="min-w-0 shrink-0 bg-base-100 border-b border-base-300">
      <div class="flex min-w-0 flex-wrap items-center gap-2 px-3 sm:px-5 py-2">
        <a
          href="/"
          class="btn btn-ghost btn-square size-11"
          aria-label={t('script.back')}
          title={t('script.back')}
        >
          <Icon name="arrowLeft" />
        </a>
        <div class="grid min-w-0 flex-1 gap-1">
          <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
            <ScriptName {...props} />
            <ScriptStatus script={saved()} />
            <span aria-live="polite">
              <Show when={dirty()}>
                <span class="flex items-center gap-1.5 text-warning text-sm">
                  <span class="size-2 rounded-full bg-warning" />
                  {t('script.draft')}
                </span>
              </Show>
            </span>
          </div>
          <OutputDetails script={saved()} />
        </div>
        <HeaderActions {...props} />
      </div>
      <Show when={formError()}>
        {(error) => (
          <div data-save-error tabindex={-1} class="px-3 pb-3 sm:px-5">
            <ErrorAlert error={error()} />
          </div>
        )}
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
    <div class="-ms-1.5 grid min-w-0 max-w-full gap-1">
      <h1 class="min-w-0 text-lg font-semibold">
        <input
          ref={input}
          class="field-sizing-content min-w-24 max-w-full rounded-field bg-transparent px-1.5 hover:bg-base-200 focus:outline-2 focus:outline-primary aria-invalid:outline-error"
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
  const { blocked, editor, mutation, preview } = props.workspace;
  const run = useTrialLaunch(props.workspace);

  return (
    <div class="ms-auto flex min-w-0 flex-wrap items-center justify-end gap-2 max-lg:basis-full">
      <ScheduledRuns {...props} />
      <button
        type="button"
        class="btn min-h-11"
        disabled={blocked() || preview.pending() || !editor.editor()}
        aria-busy={preview.pending() ? 'true' : 'false'}
        onClick={(event) => run(event.currentTarget)}
      >
        <Icon name="play" />
        {t('script.trial')}
      </button>
      <button
        type="submit"
        class="btn btn-primary min-h-11 sm:min-w-24"
        disabled={blocked() || !editor.editor()}
        aria-busy={mutation.saving() ? 'true' : 'false'}
      >
        {t(mutation.saving() ? 'script.saving' : 'script.save')}
      </button>
    </div>
  );
};

const ScheduledRuns = (props: HeaderProps) => {
  const { t } = useI18n();
  const id = createUniqueId();
  const error = () => fieldError(props.workspace.errors.fieldError(), 'status');
  const [scheduled, setScheduled] = createSignal(
    () => props.workspace.saved().status === 'active'
  );

  return (
    <div class="grid min-w-0 gap-1 wrap-anywhere max-[24rem]:basis-full">
      <label
        class="flex min-h-11 cursor-pointer items-center gap-2 text-sm font-medium"
        title={t('script.scheduledHint')}
      >
        <input
          type="checkbox"
          role="switch"
          class="toggle toggle-primary toggle-sm"
          name="status"
          disabled={props.workspace.blocked()}
          value="active"
          defaultChecked={props.workspace.saved().status === 'active'}
          aria-checked={scheduled() ? 'true' : 'false'}
          onChange={(event) => setScheduled(event.currentTarget.checked)}
          aria-invalid={error() ? 'true' : undefined}
          aria-describedby={error() ? `${id} ${id}-error` : id}
        />
        {t('script.scheduled')}
      </label>
      <p id={id} class="sr-only">
        {t('script.scheduledHint')}
      </p>
      <FieldError id={`${id}-error`} error={error()} />
    </div>
  );
};

const OutputDetails = (props: { script: ScriptDetail }) => {
  const { t } = useI18n();

  return (
    <div class="flex min-w-0 items-center gap-x-2 text-sm">
      <span class="sr-only">{t('script.outputUrl')}</span>
      <span
        class="min-w-0 truncate font-mono text-xs text-base-content/70"
        title={props.script.output_url}
      >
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
  );
};

type TrialLaunch = { keyboardButton?: HTMLButtonElement };

const useTrialLaunch = (workspace: Workspace) => {
  const { preview, refs } = workspace;
  let launch: TrialLaunch | undefined;
  const run = (button: HTMLButtonElement) => {
    launch = {
      keyboardButton: button.matches(':focus-visible') ? button : undefined,
    };
    workspace.actions.trial();
  };
  const takeLaunch = () => {
    const submitted = launch;
    launch = undefined;

    return submitted;
  };
  createEffect(
    () => {
      if (preview.pending()) return null;
      return {
        visible: Boolean(preview.result() || preview.error()),
        marked: preview.marked(),
      };
    },
    (outcome) => {
      if (!outcome) return;
      const launch = takeLaunch();
      if (!launch || !outcome.visible || outcome.marked) return;
      if (
        refs.output?.closest('[hidden]') ||
        document.querySelector('dialog[open]')
      )
        return;
      const heading = refs.output?.querySelector('h2');
      if (heading) revealResult(heading, launch.keyboardButton);
    }
  );

  return run;
};

const revealResult = (heading: HTMLElement, button?: HTMLButtonElement) => {
  heading.scrollIntoView({ block: 'nearest', behavior: 'instant' });
  const active = document.activeElement;
  if (button && (active === button || active === document.body)) {
    heading.tabIndex = -1;
    heading.focus({ preventScroll: true });
  }
};
