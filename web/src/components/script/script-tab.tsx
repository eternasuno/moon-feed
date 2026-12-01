import { createMemo, Errored, Loading, lazy, onCleanup, Show } from 'solid-js';
import { getProcessor } from '../../script-api';
import { LoadError, LoadingStatus } from '../layout';

const ScriptWorkspace = lazy(() => import('./script-workspace'));

export type ScriptTabProps = { feedId: string };

export const ScriptTab = (props: ScriptTabProps) => (
  <Show when={props.feedId} keyed>
    {(feedId) => (
      <Errored
        fallback={(error, reset) => <LoadError error={error()} retry={reset} />}
      >
        <Loading fallback={<LoadingStatus />}>
          <LoadedScript feedId={feedId} />
        </Loading>
      </Errored>
    )}
  </Show>
);

const LoadedScript = (props: ScriptTabProps) => {
  const processor = createMemo(
    () => {
      const controller = new AbortController();
      onCleanup(() => controller.abort());

      return getProcessor(props.feedId, controller.signal);
    },
    { name: 'saved feed script' }
  );

  return (
    <Show when={processor()} keyed>
      {(initial) => (
        <ScriptWorkspace feedId={props.feedId} initial={initial.code} />
      )}
    </Show>
  );
};
