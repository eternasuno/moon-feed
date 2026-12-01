import { ScriptDocs } from './script-docs';
import { ScriptEditor } from './script-editor';
import { ScriptTrial } from './script-trial';
import { useScriptEditor } from './use-script-editor';

const ScriptWorkspace = (props: { feedId: string; initial: string }) => {
  let parent: HTMLDivElement | undefined;
  const state = useScriptEditor(
    () => props.feedId,
    () => props.initial,
    () => parent
  );

  return (
    <div class="grid items-start gap-4 lg:grid-cols-2">
      <ScriptEditor
        feedId={props.feedId}
        state={state}
        mount={(element) => {
          parent = element;
        }}
      />
      <div class="grid min-w-0 gap-4">
        <ScriptDocs />
        <ScriptTrial
          feedId={props.feedId}
          ready={Boolean(state.editor())}
          readCode={() => state.editor()?.text()}
        />
      </div>
    </div>
  );
};

export default ScriptWorkspace;
