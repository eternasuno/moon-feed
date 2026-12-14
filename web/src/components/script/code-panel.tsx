import { createEffect, createUniqueId, Show } from 'solid-js';
import { getScriptDocs } from '../../api/scripts';
import { useI18n } from '../../i18n';
import { DocsButton } from '../docs-dialog';
import { ErrorAlert } from '../feedback';
import { fieldError } from '../form-fields';
import { Icon } from '../icons';
import { scriptErrorLine } from './code-mirror';
import { ScriptLogs } from './script-logs';
import { TrialOutput } from './script-trial';
import type { Workspace } from './use-workspace';

type TrialLaunch = { code: string; keyboardButton?: HTMLButtonElement };

export const CodePanel = (props: { workspace: Workspace }) => {
  let launch: TrialLaunch | undefined;
  const run = (button: HTMLButtonElement) => {
    const session = props.workspace.editor.editor();
    if (!session) return;
    launch = {
      code: session.text(),
      keyboardButton: button.matches(':focus-visible') ? button : undefined,
    };
    props.workspace.actions.trial();
  };
  const takeLaunch = () => {
    const submitted = launch;
    launch = undefined;
    return submitted;
  };
  const errorId = createUniqueId();
  const codeError = () =>
    fieldError(props.workspace.errors.saveError(), 'code');
  useCodeErrorDescription(
    () => props.workspace.editor.editor()?.view.contentDOM,
    codeError,
    errorId
  );

  return (
    <div class="grid min-w-0 gap-4">
      <div class="@container min-w-0 overflow-hidden rounded-box border border-base-300 bg-base-100 transition-colors has-[.cm-focused]:border-primary/60 [--editor-height:clamp(18rem,calc(100dvh-20rem),40rem)]">
        <CodeActions workspace={props.workspace} run={run} />
        <div class="grid min-w-0 @4xl:grid-cols-[minmax(0,1fr)_minmax(20rem,26rem)]">
          <div
            ref={(host) => {
              props.workspace.refs.editorHost = host;
            }}
            class="min-w-0"
          />
          <RunOutput workspace={props.workspace} takeLaunch={takeLaunch} />
        </div>
      </div>
      <Show when={codeError()}>
        {(error) => <ErrorAlert id={errorId} error={error()} />}
      </Show>
    </div>
  );
};

const revealResult = (heading: HTMLElement, button?: HTMLButtonElement) => {
  heading.scrollIntoView({ block: 'nearest', behavior: 'instant' });
  const active = document.activeElement;
  if (
    button &&
    (active === button || active === document.body) &&
    !document.querySelector('dialog[open]')
  ) {
    heading.tabIndex = -1;
    heading.focus({ preventScroll: true });
  }
};

const RunOutput = (props: {
  workspace: Workspace;
  takeLaunch: () => TrialLaunch | undefined;
}) => {
  const { t } = useI18n();
  const { preview } = props.workspace;
  let output: HTMLDivElement | undefined;
  createEffect(
    () => {
      if (preview.pending()) return null;
      const result = preview.result();
      const error = result?.error ?? preview.error();
      const line = scriptErrorLine(error);
      const session = props.workspace.editor.editor();
      const lines = session?.view.state.doc.lines ?? 0;
      const editorError =
        fieldError(error, 'code') || (line > 0 && line <= lines);
      return {
        visible: Boolean(result || error),
        errorCode: editorError ? session?.text() : undefined,
      };
    },
    (outcome) => {
      if (!outcome) return;
      const launch = props.takeLaunch();
      if (!launch || !outcome.visible || outcome.errorCode === launch.code)
        return;
      if (output?.closest('[hidden]')) return;
      const heading = output?.querySelector('h2');
      if (heading) revealResult(heading, launch.keyboardButton);
    }
  );

  return (
    <section
      aria-label={t('script.output')}
      // biome-ignore lint/a11y/noNoninteractiveTabindex: scrollable pane must be keyboard reachable
      tabindex={0}
      class="grid min-w-0 content-start divide-y divide-base-300 border-t border-base-300 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary @4xl:h-(--editor-height) @4xl:overflow-y-auto @4xl:border-s @4xl:border-t-0"
    >
      <div class="grid min-w-0 gap-4 p-4 sm:p-5">
        <div ref={output} class="min-w-0 empty:hidden [&_h2]:scroll-mb-36">
          <TrialOutput result={preview.result()} error={preview.error()} />
        </div>
        <Show when={!preview.result() && !preview.error()}>
          <TrialIdle pending={preview.pending()} />
        </Show>
      </div>
      <Show when={props.workspace.saved()}>
        {(script) => (
          <div class="min-w-0 p-4 sm:p-5">
            <ScriptLogs label="script.lastLogs" logs={script().last_logs} />
          </div>
        )}
      </Show>
    </section>
  );
};

const TrialIdle = (props: { pending: boolean }) => {
  const { t } = useI18n();

  return (
    <Show
      when={props.pending}
      fallback={
        <p class="text-sm text-base-content/70">{t('script.trialHint')}</p>
      }
    >
      <div
        class="grid gap-3 [&>*]:motion-reduce:animate-none"
        aria-hidden="true"
      >
        <div class="skeleton h-4 w-28" />
        <div class="skeleton h-3 w-48" />
        <div class="skeleton mt-2 h-16 w-full" />
        <div class="skeleton h-3 w-5/6" />
        <div class="skeleton h-3 w-2/3" />
      </div>
    </Show>
  );
};

const useCodeErrorDescription = (
  getContent: () => HTMLElement | undefined,
  codeError: () => unknown,
  errorId: string
) => {
  createEffect(
    () => ({ content: getContent(), invalid: Boolean(codeError()) }),
    ({ content, invalid }) => {
      if (!content) return;

      if (invalid) {
        content.setAttribute('aria-invalid', 'true');
        content.setAttribute('aria-describedby', errorId);
      } else {
        content.removeAttribute('aria-invalid');
        content.removeAttribute('aria-describedby');
      }
    },
    { name: 'script editor error description' }
  );
};

const CodeActions = (props: {
  workspace: Workspace;
  run: (button: HTMLButtonElement) => void;
}) => {
  const { t } = useI18n();
  const pending = () => props.workspace.preview.pending();

  return (
    <div class="flex flex-wrap items-center justify-end gap-2 border-base-300 border-b px-3 py-2">
      <div class="me-auto">
        <DocsButton
          label={t('script.docs')}
          closeLabel={t('script.closeDocs')}
          copyLabel={t('script.copyDocs')}
          load={getScriptDocs}
          disabled={props.workspace.blocked()}
        />
      </div>
      <span role="status" class="text-sm text-base-content/80 empty:sr-only">
        <Show when={pending()}>{t('script.trialPending')}</Show>
      </span>
      <button
        type="button"
        class="btn btn-primary btn-soft btn-sm"
        disabled={
          props.workspace.blocked() ||
          pending() ||
          !props.workspace.editor.editor()
        }
        aria-busy={pending() ? 'true' : 'false'}
        onClick={(event) => props.run(event.currentTarget)}
      >
        <Icon name="play" />
        {t('script.trial')}
      </button>
    </div>
  );
};
