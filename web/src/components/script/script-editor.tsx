import { createSignal, Show } from 'solid-js';
import { useI18n } from '../../i18n';
import { ConfirmDialog } from '../confirm-dialog';
import { ErrorAlert } from '../feedback';
import { Icon } from '../icons';
import { useToast } from '../toast';
import { type ScriptEditorState, saveScript } from './use-script-editor';

export const useScriptSave = (
  state: ScriptEditorState,
  feedId: () => string
) => {
  const { t } = useI18n();
  const toast = useToast();
  const [confirming, setConfirming] = createSignal(false, {
    name: 'confirm clearing script',
  });
  const save = async (allowEmpty = false) => {
    setConfirming(false);
    const outcome = await saveScript(state, feedId(), allowEmpty);
    if (outcome === 'confirm-clear') setConfirming(true);
    if (outcome === 'saved') toast.show(t('script.saved'));
  };

  return { save, confirming, setConfirming };
};

type ScriptSave = ReturnType<typeof useScriptSave>;

export const ScriptToolbar = (props: {
  state: ScriptEditorState;
  save: ScriptSave;
}) => {
  const { t } = useI18n();
  const saving = () => props.state.result().status === 'saving';
  const discard = () => {
    props.state.editor()?.discard();
    props.state.setDirty(false);
    props.state.setResult({ status: 'idle' });
  };

  return (
    <div class="sticky bottom-0 z-10 flex flex-wrap items-center justify-between gap-3 rounded-box border border-base-300 bg-base-100/95 px-4 py-2.5 shadow-sm backdrop-blur">
      <DraftStatus dirty={props.state.dirty()} />
      <div class="flex flex-wrap items-center gap-2">
        <Show when={props.state.dirty()}>
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            disabled={saving()}
            onClick={discard}
          >
            {t('script.discard')}
          </button>
        </Show>
        <button
          type="button"
          class="btn btn-primary btn-sm"
          title={t('script.shortcut')}
          disabled={!props.state.editor() || saving()}
          onClick={() => void props.save.save()}
        >
          <Show when={saving()} fallback={<Icon name="save" />}>
            <span class="loading loading-spinner loading-xs" />
          </Show>
          {saving() ? t('script.saving') : t('script.save')}
        </button>
      </div>
      <ConfirmDialog
        open={props.save.confirming()}
        title={t('script.clearTitle')}
        message={t('script.clearConfirm')}
        confirmLabel={t('script.clearAction')}
        onConfirm={() => void props.save.save(true)}
        onClose={() => props.save.setConfirming(false)}
      />
    </div>
  );
};

const DraftStatus = (props: { dirty: boolean }) => {
  const { t } = useI18n();

  return (
    <span class="flex items-center gap-2 text-sm" role="status">
      <span
        class={['status', props.dirty ? 'status-warning' : 'status-success']}
        aria-hidden="true"
      />
      {props.dirty ? t('script.draft') : t('script.clean')}
    </span>
  );
};

export const ScriptEditor = (props: {
  state: ScriptEditorState;
  mount: (element: HTMLDivElement) => void;
}) => {
  const failure = () => {
    const result = props.state.result();

    return result.status === 'error' ? result.error : undefined;
  };

  return (
    <section class="grid min-w-0 content-start gap-3">
      <Show when={failure()}>{(error) => <ErrorAlert error={error()} />}</Show>
      <div
        class="min-w-0 overflow-hidden rounded-box border border-base-300 bg-base-100 [&_.cm-editor]:h-[min(70vh,40rem)] [&_.cm-editor]:text-sm [&_.cm-focused]:outline-none [&_.cm-gutters]:border-base-300 [&_.cm-gutters]:bg-base-200"
        ref={(element) => props.mount(element)}
      />
    </section>
  );
};
