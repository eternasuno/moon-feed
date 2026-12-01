import { ScriptDocs } from './script-docs';
import { ScriptEditor, ScriptToolbar, useScriptSave } from './script-editor';
import { ScriptTrial } from './script-trial';
import { useScriptEditor } from './use-script-editor';

const ScriptWorkspace = (props: { feedId: string; initial: string }) => {
  let parent: HTMLDivElement | undefined;
  let save: ReturnType<typeof useScriptSave> | undefined;
  const state = useScriptEditor({
    feedId: () => props.feedId,
    initial: () => props.initial,
    parent: () => parent,
    onSave: () => void save?.save(),
  });
  save = useScriptSave(state, () => props.feedId);

  return (
    <div class="grid gap-4">
      <div class="grid items-start gap-4 xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <ScriptEditor
          state={state}
          mount={(element) => {
            parent = element;
          }}
        />
        <ScriptDocs />
      </div>
      <ScriptTrial
        feedId={props.feedId}
        ready={Boolean(state.editor())}
        readCode={() => state.editor()?.text()}
      />
      <ScriptToolbar state={state} save={save} />
    </div>
  );
};

export default ScriptWorkspace;
