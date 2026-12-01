import { Show } from 'solid-js';
import { useI18n } from '../../i18n';
import type { Item, TrialOutcome } from '../../types';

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
      <div class="card-body gap-3 p-3 text-sm">
        <header class="flex flex-wrap items-center gap-2">
          <h3 class="font-semibold">
            {t('script.sample', { number: props.number })}
          </h3>
          <span class={['badge badge-sm', badgeClasses[status()]]}>
            {t(`script.status.${status()}`)}
          </span>
        </header>
        <Show when={error()}>
          {(message) => <p class="wrap-anywhere text-error">{message()}</p>}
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
            <h4 class="font-medium">{t('script.logs')}</h4>
            <pre class="max-h-40 overflow-auto rounded bg-base-200 p-2 text-xs">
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

  return (
    <div class="grid gap-1 border-t border-base-300 pt-2">
      <h4 class="font-semibold">{props.heading}</h4>
      <Show when={props.item} fallback={<p>{t('script.emptyValue')}</p>}>
        {(item) => (
          <>
            <dl class="grid gap-1 wrap-anywhere">
              <dt class="font-medium">{t('script.title')}</dt>
              <dd>{item().title || t('script.emptyValue')}</dd>
              <dt class="font-medium">{t('script.link')}</dt>
              <dd>{item().link || t('script.emptyValue')}</dd>
              <dt class="font-medium">{t('script.description')}</dt>
              <dd class="whitespace-pre-wrap">
                {item().description || t('script.emptyValue')}
              </dd>
              <dt class="font-medium">{t('script.pubDate')}</dt>
              <dd>{item().pubDate || t('script.emptyValue')}</dd>
            </dl>
            <Show when={item().content}>
              <p class="font-medium">{t('script.content')}</p>
              <iframe
                class="h-32 w-full rounded border border-base-300 bg-white"
                title={props.previewTitle}
                sandbox=""
                srcdoc={item().content}
              />
            </Show>
          </>
        )}
      </Show>
    </div>
  );
};
