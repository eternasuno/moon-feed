import { Show } from 'solid-js';
import { useI18n } from '../../i18n';
import {
  type SaveResult,
  type ScriptEditorState,
  saveScript,
} from './use-script-editor';

export const ScriptEditor = (props: {
  feedId: string;
  state: ScriptEditorState;
  mount: (element: HTMLDivElement) => void;
}) => {
  const { t } = useI18n();
  const state = () => props.state;
  const saving = () => state().result().status === 'saving';
  const discard = () => {
    state().editor()?.discard();
    state().setDirty(false);
    state().setResult({ status: 'idle' });
  };

  return (
    <section class="grid min-w-0 gap-3 self-start">
      <h2 class="text-lg font-semibold">{t('script.editor')}</h2>
      <DraftNotice
        visible={state().dirty()}
        disabled={saving()}
        discard={discard}
      />
      <div
        class="min-w-0 overflow-hidden rounded-box border border-base-300 bg-base-100 [&_.cm-editor]:min-h-80 [&_.cm-editor]:max-h-[70vh] [&_.cm-editor]:text-sm"
        ref={(element) => props.mount(element)}
      />
      <SaveControls
        ready={Boolean(state().editor())}
        result={state().result()}
        save={() =>
          void saveScript(state(), props.feedId, () =>
            window.confirm(t('script.clearConfirm'))
          )
        }
      />
    </section>
  );
};

const DraftNotice = (props: {
  visible: boolean;
  disabled: boolean;
  discard: () => void;
}) => {
  const { t } = useI18n();

  return (
    <Show when={props.visible}>
      <div class="alert alert-warning flex flex-wrap justify-between gap-2">
        <span role="status">{t('script.unsaved')}</span>
        <button
          type="button"
          class="btn btn-sm"
          disabled={props.disabled}
          onClick={props.discard}
        >
          {t('script.discard')}
        </button>
      </div>
    </Show>
  );
};

const SaveControls = (props: {
  ready: boolean;
  result: SaveResult;
  save: () => void;
}) => {
  const { t, translateError } = useI18n();
  const saving = () => props.result.status === 'saving';
  const failure = () =>
    props.result.status === 'error' ? props.result : undefined;

  return (
    <div class="grid justify-items-start gap-2">
      <button
        type="button"
        class="btn btn-primary"
        disabled={!props.ready || saving()}
        onClick={props.save}
      >
        {saving() ? t('script.saving') : t('script.save')}
      </button>
      <Show when={props.result.status === 'saved'}>
        <p class="alert alert-success" role="status">
          {t('script.saved')}
        </p>
      </Show>
      <Show when={failure()}>
        {(result) => (
          <p class="alert alert-error wrap-anywhere" role="alert">
            {translateError(result().error)}
          </p>
        )}
      </Show>
    </div>
  );
};
