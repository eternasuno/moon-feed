import { marked } from 'marked';
import { createMemo } from 'solid-js';
import { getScriptDocs } from '../../api/scripts';
import { useI18n } from '../../i18n';
import { withAbort } from '../../resources';
import { AsyncBoundary, CopyButton } from '../feedback';

export const ScriptDocs = () => {
  const { t } = useI18n();

  return (
    <aside class="grid min-w-0 content-start gap-3 rounded-box border border-base-300 bg-base-100 p-4">
      <h2 class="font-semibold">{t('script.docs')}</h2>
      <AsyncBoundary>
        <LoadedDocs />
      </AsyncBoundary>
    </aside>
  );
};

const LoadedDocs = () => {
  const { t } = useI18n();
  const markdown = createMemo(() => withAbort(getScriptDocs), {
    name: 'script documentation Markdown',
  });
  const html = createMemo(() => marked.parse(markdown(), { async: false }), {
    name: 'script documentation HTML',
  });

  return (
    <>
      <CopyButton
        text={markdown()}
        label={t('script.copyDocs')}
        class="btn btn-sm justify-self-start"
        showLabel
      />
      {/* /api/script-docs serves Moonfeed's embedded documentation. */}
      <div
        class="prose prose-sm max-h-160 max-w-none overflow-auto wrap-anywhere"
        innerHTML={html()}
      />
    </>
  );
};
