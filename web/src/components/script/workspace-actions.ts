import type { ScriptDetail, ScriptInput, TrialRequest } from '../../api/types';
import { readOptionalNumber } from '../form-fields';
import type { useScriptTrial } from './script-trial';
import type { useScriptEditor } from './use-script-editor';
import type { useScriptSave } from './use-script-save';
import type { useEditorErrors } from './use-workspace';

const readScriptInput = (data: FormData, code: string): ScriptInput => ({
  name: String(data.get('name') ?? '').trim(),
  code,
  feed_ids: data.getAll('feed_ids').map(String),
  interval_min: readOptionalNumber(data, 'interval_min'),
  timeout_sec: readOptionalNumber(data, 'timeout_sec'),
  memory_mib: readOptionalNumber(data, 'memory_mib'),
  cache_mib: readOptionalNumber(data, 'cache_mib'),
  auth_required: data.has('auth_required'),
  status: data.get('status') === 'active' ? 'active' : 'paused',
});

type ActionInputs = {
  editor: ReturnType<typeof useScriptEditor>;
  mutation: ReturnType<typeof useScriptSave>;
  preview: ReturnType<typeof useScriptTrial>;
  saved: () => ScriptDetail;
  blocked: () => boolean;
  form: () => HTMLFormElement | undefined;
  errors: ReturnType<typeof useEditorErrors>;
};

const readTrialInput = (
  data: FormData,
  code: string,
  id: string
): TrialRequest => {
  const timeout = readOptionalNumber(data, 'timeout_sec');
  const memory = readOptionalNumber(data, 'memory_mib');

  return {
    code,
    feed_ids: data.getAll('feed_ids').map(String),
    script_id: id,
    ...(timeout === null ? {} : { timeout_sec: timeout }),
    ...(memory === null ? {} : { memory_mib: memory }),
  };
};

const reportInvalid = (
  errors: ActionInputs['errors'],
  invalid: HTMLInputElement
) => {
  const target = invalid.closest('[data-settings-panel]')
    ? 'settings'
    : 'header';
  errors.reveal(target, () => {
    invalid.focus();
    invalid.reportValidity();
  });
};

export const createWorkspaceActions = (state: ActionInputs) => ({
  save: (event: SubmitEvent & { currentTarget: HTMLFormElement }) => {
    if (event.target !== event.currentTarget) return;

    event.preventDefault();
    const session = state.editor.editor();
    const form = event.currentTarget;
    if (!session || state.blocked()) return;

    if (!form.checkValidity()) {
      const invalid = form.querySelector<HTMLInputElement>('input:invalid');
      if (invalid) reportInvalid(state.errors, invalid);

      return;
    }

    const dispose = session.startSubmission('save');
    void state.mutation
      .save(
        state.saved().id,
        readScriptInput(new FormData(form), session.text()),
        session
      )
      .finally(dispose);
  },
  trial: () => {
    const session = state.editor.editor();
    const form = state.form();
    if (!form || !session || state.blocked() || state.preview.pending()) return;

    const invalid = form.querySelector<HTMLInputElement>(
      '[name="timeout_sec"]:invalid, [name="memory_mib"]:invalid'
    );
    if (invalid) {
      reportInvalid(state.errors, invalid);

      return;
    }

    state.errors.setTab('preview');
    state.errors.setFieldError(null);
    const dispose = session.startSubmission('trial');
    void state.preview
      .run(readTrialInput(new FormData(form), session.text(), state.saved().id))
      .finally(dispose);
  },
});
