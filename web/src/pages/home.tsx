import { createMemo, createSignal, For, Show } from 'solid-js';
import { list, stats } from '../api/scripts';
import type { ScriptSummary, Stats } from '../api/types';
import { AsyncBoundary, CopyButton, EmptyState } from '../components/feedback';
import { Icon } from '../components/icons';
import { PageHeader } from '../components/page-header';
import { ScriptStatus } from '../components/script/script-header';
import { RelativeTime } from '../components/time';
import { useI18n } from '../i18n';
import { withAbort } from '../resources';

export const HomePage = () => {
  const { t } = useI18n();

  return (
    <section>
      <PageHeader
        title={t('nav.home')}
        action={
          <a class="btn btn-primary" href="/scripts/new">
            <Icon name="plus" />
            {t('scripts.new')}
          </a>
        }
      />
      <AsyncBoundary>
        <HomeDashboard />
      </AsyncBoundary>
    </section>
  );
};

const HomeDashboard = () => {
  const counts = createMemo(() => withAbort(stats), { name: 'home stats' });
  const scripts = createMemo(() => withAbort(list), { name: 'home scripts' });
  const [failedOnly, setFailedOnly] = createSignal(false, {
    name: 'failed scripts filter',
  });
  const visibleScripts = createMemo(
    () =>
      failedOnly()
        ? scripts().filter((script) => script.last_run?.status === 'failed')
        : scripts(),
    { name: 'visible scripts' }
  );

  return (
    <div class="grid gap-8">
      <HomeStats
        counts={counts()}
        failedOnly={failedOnly()}
        onToggle={() => setFailedOnly((active) => !active)}
      />
      <ScriptList scripts={visibleScripts()} failedOnly={failedOnly()} />
    </div>
  );
};

const HomeStats = (props: {
  counts: Stats;
  failedOnly: boolean;
  onToggle: () => void;
}) => {
  const { t, locale } = useI18n();

  return (
    <section
      class="grid gap-3 sm:grid-cols-3 xl:grid-cols-4"
      aria-label={t('home.stats')}
    >
      <Stat label={t('home.total')} count={props.counts.scripts.total} />
      <Stat
        label={t('home.succeeded')}
        count={props.counts.scripts.succeeded}
      />
      <button
        type="button"
        class={[
          'stat min-w-0 gap-1 rounded-box border bg-base-100 text-start hover:border-error',
          props.failedOnly ? 'border-error' : 'border-base-300',
        ]}
        aria-pressed={props.failedOnly ? 'true' : 'false'}
        onClick={() => props.onToggle()}
      >
        <span class="stat-title whitespace-normal">{t('home.failed')}</span>
        <span class="stat-value text-2xl text-error">
          {props.counts.scripts.failed}
        </span>
      </button>
      <Stat label={t('nav.feeds')} count={props.counts.feeds} />
      <Stat label={t('home.paused')} count={props.counts.scripts.paused} />
      <Stat label={t('home.running')} count={props.counts.running} />
      <Stat
        label={t('home.llmTokens')}
        count={t('home.llmUsage', {
          used: props.counts.llm.tokens_today.toLocaleString(locale()),
          limit: props.counts.llm.daily_limit
            ? props.counts.llm.daily_limit.toLocaleString(locale())
            : t('home.unlimited'),
        })}
      />
    </section>
  );
};

const Stat = (props: { label: string; count: number | string }) => (
  <dl class="stat min-w-0 gap-1 rounded-box border border-base-300 bg-base-100">
    <dt class="stat-title whitespace-normal">{props.label}</dt>
    <dd class="stat-value text-2xl">{props.count}</dd>
  </dl>
);

const ScriptList = (props: {
  scripts: Array<ScriptSummary>;
  failedOnly: boolean;
}) => {
  const { t } = useI18n();

  return (
    <section>
      <h2 class="mb-3 text-xl font-semibold">{t('scripts.title')}</h2>
      <Show
        when={props.scripts.length}
        fallback={
          <EmptyState
            icon="code"
            title={t(props.failedOnly ? 'scripts.noFailures' : 'scripts.empty')}
          />
        }
      >
        <ul class="grid gap-3" aria-label={t('scripts.title')}>
          <For each={props.scripts}>
            {(script) => <ScriptRow script={script} />}
          </For>
        </ul>
      </Show>
    </section>
  );
};

const ScriptRow = (props: { script: ScriptSummary }) => {
  const { t } = useI18n();

  return (
    <li class="rounded-box border border-base-300 bg-base-100 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <a
            class="link link-hover font-semibold wrap-anywhere"
            href={`/scripts/${encodeURIComponent(props.script.id)}`}
          >
            {props.script.name}
          </a>
          <ScriptStatus script={props.script} />
        </div>
        <Show when={props.script.output_url}>
          {(url) => (
            <CopyButton
              text={url()}
              label={t('scripts.copyUrl', { name: props.script.name })}
            />
          )}
        </Show>
      </div>
      <ScriptRunDetails script={props.script} />
    </li>
  );
};

const ScriptRunDetails = (props: { script: ScriptSummary }) => {
  const { t } = useI18n();

  return (
    <dl class="mt-3 flex flex-wrap gap-x-8 gap-y-2 text-sm">
      <div>
        <dt class="text-base-content/70">{t('scripts.lastRun')}</dt>
        <dd>
          <RelativeTime
            value={
              props.script.started_at ??
              props.script.last_run?.started_at ??
              null
            }
          />
        </dd>
      </div>
      <div>
        <dt class="text-base-content/70">{t('scripts.lastSuccess')}</dt>
        <dd>
          <RelativeTime value={props.script.last_success_at} />
        </dd>
      </div>
      <Show when={props.script.last_run?.error}>
        {(error) => (
          <div class="min-w-0">
            <dt class="text-base-content/70">{t('scripts.lastError')}</dt>
            <dd class="wrap-anywhere text-error">{error()}</dd>
          </div>
        )}
      </Show>
    </dl>
  );
};
