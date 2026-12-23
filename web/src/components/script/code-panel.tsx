import { createEffect, createUniqueId, Show } from 'solid-js';
import { getScriptDocs } from '../../api/scripts';
import { useI18n } from '../../i18n';
import { DocsButton } from '../docs-dialog';
import { ErrorAlert } from '../feedback';
import { fieldError } from '../form-fields';
import { FeedPicker } from './feed-picker';
import { ScriptLogs } from './script-logs';
import { TrialOutput } from './script-trial';
import type { Workspace } from './use-workspace';

export const CodePanel = (props: { workspace: Workspace }) => {
  const errorId = createUniqueId();
  const codeError = () =>
    fieldError(props.workspace.errors.saveError(), 'code');
  useCodeErrorDescription(
    () => props.workspace.editor.editor()?.view.contentDOM,
    codeError,
    errorId
  );

  return (
    <div class="grid min-w-0 grid-rows-[auto_minmax(0,1fr)_auto] bg-base-100 [--editor-height:60dvh] workbench:[--editor-height:100%] workbench:min-h-0 has-[.cm-focused]:outline-2 has-[.cm-focused]:-outline-offset-2 has-[.cm-focused]:outline-primary">
      <CodeActions workspace={props.workspace} />
      <div
        ref={(host) => {
          props.workspace.refs.editorHost = host;
        }}
        onInput={(event) => event.stopPropagation()}
        onChange={(event) => event.stopPropagation()}
        class="min-w-0 min-h-0 h-(--editor-height) overflow-hidden"
      />
      <Show when={codeError()}>
        {(error) => (
          <div data-save-error tabindex={-1} class="p-3">
            <ErrorAlert id={errorId} error={error()} />
          </div>
        )}
      </Show>
    </div>
  );
};

export const RunOutput = (props: { workspace: Workspace }) => {
  const { t } = useI18n();
  const { preview, saved, refs } = props.workspace;

  return (
    <section aria-label={t('script.output')} class="grid min-w-0 gap-5">
      <div class="grid min-w-0 gap-4">
        <span role="status" class="text-sm text-base-content/70 empty:sr-only">
          <Show when={preview.pending()}>{t('script.trialPending')}</Show>
        </span>
        <div
          ref={(output) => {
            refs.output = output;
          }}
          class="min-w-0 empty:hidden [&_h2]:scroll-mb-36"
        >
          <TrialOutput result={preview.result()} error={preview.error()} />
        </div>
        <Show when={!preview.result() && !preview.error()}>
          <TrialIdle pending={preview.pending()} />
        </Show>
      </div>
      <section class="grid min-w-0 gap-4 border-t border-base-300 pt-5">
        <Show when={saved().last_run?.error}>
          {(error) => (
            <div class="text-error wrap-anywhere">
              <h2 class="font-semibold">{t('scripts.lastError')}</h2>
              <p class="whitespace-pre-wrap">{error()}</p>
            </div>
          )}
        </Show>
        <ScriptLogs label="script.lastLogs" logs={saved().last_logs} />
      </section>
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
      <div class="grid gap-3" aria-hidden="true">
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

const CodeActions = (props: { workspace: Workspace }) => {
  const { t } = useI18n();

  return (
    <div class="flex min-w-0 items-center justify-between gap-2 border-base-300 border-b px-3 py-1.5">
      <FeedPicker workspace={props.workspace} />
      <DocsButton
        label={t('script.docs')}
        closeLabel={t('script.closeDocs')}
        copyLabel={t('script.copyDocs')}
        load={getScriptDocs}
        disabled={props.workspace.blocked()}
      />
    </div>
  );
};
