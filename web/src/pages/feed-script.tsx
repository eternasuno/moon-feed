import { createMemo, lazy, Show } from 'solid-js';
import { getProcessor } from '../api/script';
import { AsyncBoundary } from '../components/feedback';
import { withAbort } from '../resources';
import { useFeed } from './feed-detail';

const ScriptWorkspace = lazy(
  () => import('../components/script/script-workspace')
);

export const FeedScriptPage = () => (
  <AsyncBoundary>
    <LoadedScript />
  </AsyncBoundary>
);

const LoadedScript = () => {
  const { feed } = useFeed();
  const feedId = createMemo(() => feed().id);
  const processor = createMemo(
    () => withAbort((signal) => getProcessor(feedId(), signal)),
    { name: 'saved feed script' }
  );

  return (
    <Show when={processor()} keyed>
      {(initial) => (
        <ScriptWorkspace feedId={feedId()} initial={initial.code} />
      )}
    </Show>
  );
};
