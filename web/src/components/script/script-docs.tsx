import { marked } from 'marked';
import { createMemo } from 'solid-js';
import { getScriptDocs } from '../../api/script';
import { useI18n } from '../../i18n';
import { withAbort } from '../../resources';
import { AsyncBoundary, CopyButton } from '../feedback';
import { Icon } from '../icons';

export const ScriptDocs = () => (
  <aside
    class="grid min-w-0 content-start overflow-hidden rounded-box border border-base-300 bg-base-100 xl:sticky xl:top-4"
    aria-labelledby="script-docs-title"
  >
    <AsyncBoundary>
      <LoadedDocs />
    </AsyncBoundary>
  </aside>
);

const LoadedDocs = () => {
  const { t } = useI18n();
  const markdown = createMemo(() => withAbort(getScriptDocs), {
    name: 'script documentation Markdown',
  });
  const html = createMemo(() => marked(markdown(), { async: false }), {
    name: 'script documentation HTML',
  });

  return (
    <>
      <header class="flex items-center justify-between gap-2 border-b border-base-300 px-4 py-2.5">
        <h2
          id="script-docs-title"
          class="flex items-center gap-2 text-sm font-semibold"
        >
          <Icon name="book" />
          {t('script.panel.docs')}
        </h2>
        <CopyButton
          text={markdown()}
          label={t('script.docs.copy')}
          class="btn btn-ghost btn-xs"
          showLabel
        />
      </header>
      {/* The server embeds this Markdown from Moonfeed's own documentation. */}
      <div
        class="prose prose-sm max-h-[min(70vh,40rem)] max-w-none overflow-y-auto px-4 py-3 wrap-anywhere [&_table]:block [&_table]:overflow-x-auto [&_td]:min-w-24 [&_th]:min-w-24"
        innerHTML={html()}
      />
    </>
  );
};
