import { marked } from 'marked';
import {
  createMemo,
  createSignal,
  Errored,
  Loading,
  onCleanup,
  Show,
} from 'solid-js';
import { useI18n } from '../../i18n';
import { getScriptDocs } from '../../script-api';
import { LoadError, LoadingStatus } from '../layout';

export const ScriptDocs = () => {
  const { t } = useI18n();

  return (
    <details class="collapse collapse-arrow border border-base-300 bg-base-100">
      <summary class="collapse-title font-semibold">{t('script.docs')}</summary>
      <div class="collapse-content min-w-0">
        <Errored
          fallback={(error, reset) => (
            <LoadError error={error()} retry={reset} />
          )}
        >
          <Loading fallback={<LoadingStatus />}>
            <LoadedDocs />
          </Loading>
        </Errored>
      </div>
    </details>
  );
};

const LoadedDocs = () => {
  const markdown = createMemo(
    () => {
      const controller = new AbortController();
      onCleanup(() => controller.abort());

      return getScriptDocs(controller.signal);
    },
    { name: 'script documentation Markdown' }
  );
  const html = createMemo(() => marked(markdown(), { async: false }), {
    name: 'script documentation HTML',
  });

  return (
    <div class="grid gap-3">
      <CopyDocs markdown={markdown()} />
      {/* The server embeds this Markdown from Moonfeed's own documentation. */}
      <div class="prose prose-sm max-w-none wrap-anywhere" innerHTML={html()} />
    </div>
  );
};

const CopyDocs = (props: { markdown: string }) => {
  const { t } = useI18n();
  const [status, setStatus] = createSignal<'idle' | 'copied' | 'error'>(
    'idle',
    { name: 'copy script docs status' }
  );
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(props.markdown);
      setStatus('copied');
    } catch {
      setStatus('error');
    }
  };

  return (
    <div class="flex flex-wrap items-center gap-2">
      <button type="button" class="btn btn-sm" onClick={() => void copy()}>
        {t('script.copy')}
      </button>
      <Show when={status() === 'copied'}>
        <span class="text-sm" role="status">
          {t('script.copied')}
        </span>
      </Show>
      <Show when={status() === 'error'}>
        <p class="alert alert-error" role="alert">
          {t('script.copyFailed')}
        </p>
      </Show>
    </div>
  );
};
