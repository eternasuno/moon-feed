import { For, Show } from 'solid-js';
import { type MessageKey, useI18n } from '../../i18n';
import { CopyButton } from '../feedback';

export const ScriptLogs = (props: {
  label: MessageKey;
  logs: Array<string>;
}) => {
  const { t } = useI18n();

  return (
    <section class="grid min-w-0 gap-2">
      <h3 class="text-sm font-semibold">{t(props.label)}</h3>
      <Show
        when={props.logs.length}
        fallback={
          <p class="text-sm text-base-content/70">{t('script.noLogs')}</p>
        }
      >
        <div class="group relative min-w-0">
          <section
            aria-label={t(props.label)}
            // biome-ignore lint/a11y/noNoninteractiveTabindex: scrollable log must be keyboard reachable
            tabindex={0}
            class="max-h-80 overflow-auto rounded-box bg-base-200 py-3 pr-16 pl-3 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <pre class="text-xs leading-relaxed whitespace-normal">
              <For each={props.logs}>
                {(line) => (
                  <span class="block pl-4 -indent-4 whitespace-pre-wrap wrap-anywhere">
                    {line}
                    {'\n'}
                  </span>
                )}
              </For>
            </pre>
          </section>
          <CopyButton
            class="btn btn-sm btn-square absolute top-2 right-6 border-base-300 bg-base-100 opacity-0 shadow-sm group-focus-within:opacity-100 group-hover:opacity-100"
            text={props.logs.join('\n')}
            label={t('script.copyLogs', { name: t(props.label) })}
          />
        </div>
      </Show>
    </section>
  );
};
