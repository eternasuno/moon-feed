import { Show } from 'solid-js';
import type { Item, TrialOutcome } from '../../api/types';
import { useI18n } from '../../i18n';

export type TrialResult = { item: Item } & (
  | { outcome: TrialOutcome; requestError?: never }
  | { outcome?: never; requestError: unknown }
);

const badgeClasses = {
  processed: 'badge-success',
  filtered: 'badge-neutral',
  failed: 'badge-error',
};

export const TrialResultCard = (props: {
  result: TrialResult;
  number: number;
}) => {
  const { t, translateError } = useI18n();
  const status = () => props.result.outcome?.status ?? 'failed';
  const error = () => {
    const result = props.result;

    return result.outcome
      ? result.outcome.error
      : translateError(result.requestError);
  };

  return (
    <article class="card min-w-0 border border-base-300 bg-base-100">
      <div class="card-body gap-3 p-4 text-sm">
        <header class="flex items-center justify-between gap-2">
          <h3 class="font-semibold">
            {t('script.sample', { number: props.number })}
          </h3>
          <span class={['badge badge-soft badge-sm', badgeClasses[status()]]}>
            {t(`items.status.${status()}`)}
          </span>
        </header>
        <Show when={error()}>
          {(message) => (
            <pre class="overflow-x-auto rounded-field bg-error/10 p-2 text-xs whitespace-pre-wrap text-error wrap-anywhere">
              {message()}
            </pre>
          )}
        </Show>
        <ItemDetails
          heading={t('script.before')}
          item={props.result.item}
          previewTitle={t('script.beforeContent')}
        />
        <ItemDetails
          heading={t('script.after')}
          item={props.result.outcome?.output}
          previewTitle={t('script.afterContent')}
        />
        <Show when={props.result.outcome?.logs?.length}>
          <div class="grid gap-1">
            <h4 class="text-xs font-semibold uppercase text-base-content/60">
              {t('script.logs')}
            </h4>
            <pre class="max-h-40 overflow-auto rounded-field bg-neutral p-2 font-mono text-xs text-neutral-content">
              {props.result.outcome?.logs?.join('\n')}
            </pre>
          </div>
        </Show>
      </div>
    </article>
  );
};

const ItemDetails = (props: {
  heading: string;
  item?: Item | null;
  previewTitle: string;
}) => {
  const { t } = useI18n();
  const empty = () => t('script.emptyValue');

  return (
    <section class="grid gap-1.5 border-t border-base-300 pt-3">
      <h4 class="text-xs font-semibold uppercase text-base-content/60">
        {props.heading}
      </h4>
      <Show when={props.item} fallback={<p>{empty()}</p>}>
        {(item) => (
          <>
            <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 wrap-anywhere">
              <dt class="text-base-content/60">{t('script.title')}</dt>
              <dd class="font-medium">{item().title || empty()}</dd>
              <dt class="text-base-content/60">{t('script.link')}</dt>
              <dd>{item().link || empty()}</dd>
              <dt class="text-base-content/60">{t('script.description')}</dt>
              <dd class="line-clamp-4 whitespace-pre-wrap">
                {item().description || empty()}
              </dd>
              <dt class="text-base-content/60">{t('script.pubDate')}</dt>
              <dd>{item().pubDate || empty()}</dd>
            </dl>
            <Show when={item().content}>
              <iframe
                class="h-40 w-full rounded-field border border-base-300 bg-white"
                title={props.previewTitle}
                sandbox=""
                srcdoc={item().content}
              />
            </Show>
          </>
        )}
      </Show>
    </section>
  );
};
