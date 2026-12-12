import { createMemo, createSignal, For, Show } from 'solid-js';
import { list, stats } from '../api/scripts';
import type { ScriptSummary, Stats } from '../api/types';
import { AsyncBoundary, CopyButton, EmptyState } from '../components/feedback';
import { Icon } from '../components/icons';
import { PageHeader } from '../components/page-header';
import { OutputLock, ScriptStatus } from '../components/status-badge';
import { RelativeTime } from '../components/time';
import { formatTokens } from '../format';
import { useI18n } from '../i18n';
import { withAbort } from '../resources';

const NewScript = () => {
  const { t } = useI18n();

  return (
    <a class="btn btn-primary" href="/scripts/new">
      <Icon name="plus" />
      {t('scripts.new')}
    </a>
  );
};

export const HomePage = () => {
  const { t } = useI18n();

  return (
    <section class="@container grid min-w-0 gap-6">
      <PageHeader title={t('nav.home')} actions={<NewScript />} />
      <AsyncBoundary>
        <Dashboard />
      </AsyncBoundary>
    </section>
  );
};

const filters = ['all', 'failed', 'paused'] as const;

type Filter = (typeof filters)[number];

const matches: Record<
  Exclude<Filter, 'all'>,
  (script: ScriptSummary) => boolean
> = {
  failed: (script) => script.last_run?.status === 'failed',
  paused: (script) => script.status === 'paused',
};

const Dashboard = () => {
  const counts = createMemo(() => withAbort(stats), { name: 'home stats' });
  const scripts = createMemo(() => withAbort(list), { name: 'home scripts' });
  const [filter, setFilter] = createSignal<Filter>('all', {
    name: 'script filter',
  });
  const visible = createMemo(
    () => {
      const selected = filter();
      const all = scripts();

      return selected === 'all' ? all : all.filter(matches[selected]);
    },
    { name: 'visible scripts' }
  );

  return (
    <>
      <Overview counts={counts()} />
      <ScriptList
        scripts={visible()}
        all={scripts()}
        filter={filter()}
        onFilter={setFilter}
      />
    </>
  );
};

const Stat = (props: {
  label: string;
  value: number | string;
  detail?: string;
  tone?: 'error';
  class?: string;
}) => {
  const { locale } = useI18n();

  return (
    <div
      class={['grid min-w-0 content-start gap-1 bg-base-100 p-4', props.class]}
    >
      <div class="text-sm text-base-content/70">{props.label}</div>
      <div
        class={[
          'text-2xl font-semibold tabular-nums wrap-anywhere',
          { 'text-error': props.tone === 'error' },
        ]}
      >
        {props.value.toLocaleString(locale())}
      </div>
      <Show when={props.detail}>
        <div class="text-xs text-base-content/60">{props.detail}</div>
      </Show>
    </div>
  );
};

const Overview = (props: { counts: Stats }) => {
  const { t, locale } = useI18n();
  const scripts = () => props.counts.scripts;
  const tokenUsage = () =>
    t('home.llmUsage', {
      used: formatTokens(props.counts.llm.tokens_today, locale()),
      limit: props.counts.llm.daily_limit
        ? formatTokens(props.counts.llm.daily_limit, locale())
        : t('home.unlimited'),
    });

  return (
    <section
      aria-label={t('home.stats')}
      class="grid grid-cols-2 gap-px overflow-hidden rounded-box border border-base-300 bg-base-300 @2xl:grid-cols-5"
    >
      <Stat
        label={t('home.total')}
        value={scripts().total}
        detail={t('home.scriptsDetail', {
          active: scripts().active,
          paused: scripts().paused,
        })}
      />
      <Stat
        label={t('home.failed')}
        value={scripts().failed}
        tone={scripts().failed ? 'error' : undefined}
        detail={t('home.failedDetail', {
          succeeded: scripts().succeeded,
        })}
      />
      <Stat label={t('home.running')} value={props.counts.running} />
      <Stat label={t('home.feeds')} value={props.counts.feeds} />
      <Stat
        class="col-span-2 @2xl:col-span-1"
        label={t('home.llmTokens')}
        value={tokenUsage()}
      />
    </section>
  );
};

const ScriptFilter = (props: {
  scripts: Array<ScriptSummary>;
  filter: Filter;
  onFilter: (filter: Filter) => void;
}) => {
  const { t, locale } = useI18n();
  const counts = createMemo(
    () => {
      const scripts = props.scripts;
      const result = { all: scripts.length, failed: 0, paused: 0 };
      for (const script of scripts) {
        if (matches.failed(script)) result.failed++;
        if (matches.paused(script)) result.paused++;
      }

      return result;
    },
    { name: 'script filter counts' }
  );

  return (
    <fieldset class="join" aria-label={t('home.filter')}>
      <For each={filters}>
        {(filter) => (
          <button
            type="button"
            class={[
              'btn join-item btn-sm',
              props.filter === filter ? 'btn-primary btn-soft' : 'btn-ghost',
            ]}
            aria-pressed={props.filter === filter ? 'true' : 'false'}
            onClick={() => props.onFilter(filter)}
          >
            {t(`home.filter.${filter}`)}
            <span class="tabular-nums opacity-70">
              {counts()[filter].toLocaleString(locale())}
            </span>
          </button>
        )}
      </For>
    </fieldset>
  );
};

const ScriptList = (props: {
  scripts: Array<ScriptSummary>;
  all: Array<ScriptSummary>;
  filter: Filter;
  onFilter: (filter: Filter) => void;
}) => {
  const { t } = useI18n();

  return (
    <section class="grid min-w-0 gap-3" aria-label={t('scripts.title')}>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="text-lg font-semibold">{t('scripts.title')}</h2>
        <Show when={props.all.length}>
          <ScriptFilter
            scripts={props.all}
            filter={props.filter}
            onFilter={props.onFilter}
          />
        </Show>
      </div>
      <Show
        when={props.scripts.length}
        fallback={
          <EmptyScripts
            filter={props.filter}
            onReset={() => props.onFilter('all')}
          />
        }
      >
        <ul class="grid min-w-0 gap-2">
          <For each={props.scripts} keyed={(script) => script.id}>
            {(script) => <ScriptRow script={script()} />}
          </For>
        </ul>
      </Show>
    </section>
  );
};

const emptyMessages = {
  all: 'scripts.empty',
  failed: 'scripts.noFailures',
  paused: 'scripts.noPaused',
} as const;

const EmptyScripts = (props: { filter: Filter; onReset: () => void }) => {
  const { t } = useI18n();

  return (
    <div class="grid justify-items-center rounded-box border border-dashed border-base-300 bg-base-100 pb-6">
      <EmptyState title={t(emptyMessages[props.filter])} />
      <Show
        when={props.filter === 'all'}
        fallback={
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            onClick={() => props.onReset()}
          >
            {t('home.filter.showAll')}
          </button>
        }
      >
        <NewScript />
      </Show>
    </div>
  );
};

const ScriptRow = (props: { script: ScriptSummary }) => {
  const { t } = useI18n();

  return (
    <li class="relative min-w-0 rounded-box border border-base-300 bg-base-100 px-4 py-3 transition-colors hover:border-primary/40 hover:bg-primary/5">
      <div class="flex items-start justify-between gap-3">
        <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2">
          <a
            class="font-semibold wrap-anywhere after:absolute after:inset-0 after:rounded-box focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:outline-primary"
            href={`/scripts/${encodeURIComponent(props.script.id)}`}
          >
            {props.script.name}
          </a>
          <ScriptStatus script={props.script} />
        </div>
        <div class="flex items-center gap-2">
          <Show when={props.script.auth_required}>
            <OutputLock />
          </Show>
          <a
            class="btn btn-ghost btn-sm btn-square relative z-10 -my-1"
            href={`/scripts/new?from=${encodeURIComponent(props.script.id)}`}
            aria-label={t('scripts.duplicate', { name: props.script.name })}
            title={t('scripts.duplicate', { name: props.script.name })}
          >
            <Icon name="duplicate" />
          </a>
          <CopyButton
            class="btn btn-ghost btn-sm btn-square relative z-10 -my-1"
            text={props.script.output_url}
            icon="link"
            label={t('scripts.copyUrl', { name: props.script.name })}
          />
        </div>
      </div>
      <RunDetails script={props.script} />
    </li>
  );
};

const RunDetails = (props: { script: ScriptSummary }) => {
  const { t } = useI18n();
  const lastRun = () =>
    props.script.state === 'running'
      ? props.script.started_at
      : (props.script.last_run?.started_at ?? null);

  return (
    <Show when={lastRun() !== null}>
      <dl class="mt-2 flex min-w-0 flex-wrap gap-x-6 gap-y-1 text-sm">
        <div class="flex flex-wrap gap-x-2">
          <dt class="text-base-content/60">{t('scripts.lastRun')}</dt>
          <dd>
            <RelativeTime value={lastRun()} />
          </dd>
        </div>
        <div class="flex flex-wrap gap-x-2">
          <dt class="text-base-content/60">{t('scripts.lastSuccess')}</dt>
          <dd>
            <RelativeTime value={props.script.last_success_at} />
          </dd>
        </div>
        <Show when={props.script.last_run?.error}>
          {(error) => (
            <div class="w-full wrap-anywhere text-error">
              <dt class="inline font-medium">{t('scripts.lastError')}</dt>{' '}
              <dd class="inline">{error()}</dd>
            </div>
          )}
        </Show>
      </dl>
    </Show>
  );
};
