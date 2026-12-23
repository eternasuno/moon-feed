import { createMemo, createSignal, For, Show } from 'solid-js';
import type { ScriptSummary, Stats } from '../api/types';
import { AsyncBoundary, EmptyState } from '../components/feedback';
import { PageHeader } from '../components/page-header';
import { useNow } from '../components/time';
import { formatTokens } from '../format';
import { useI18n } from '../i18n';
import { usePageSignal } from '../resources';
import { type RunActions, useRunActions } from './home-actions';
import { type ScriptCreation, useScriptCreation } from './home-create';
import { useHomeRefresh } from './home-refresh';
import { ActionIcon, ScriptRow } from './home-row';

const NewScript = (props: { creation: ScriptCreation }) => {
  const { t } = useI18n();
  const pending = () => props.creation.pending() === 'new';

  return (
    <button
      type="button"
      class="btn btn-primary"
      disabled={props.creation.pending() !== null}
      aria-busy={pending() ? 'true' : undefined}
      onClick={props.creation.createNew}
    >
      <ActionIcon name="plus" pending={pending()} />
      {t('scripts.new')}
    </button>
  );
};

export const HomePage = () => {
  const { t } = useI18n();
  const creation = useScriptCreation();

  return (
    <section class="@container grid min-w-0 gap-6">
      <PageHeader
        title={t('nav.home')}
        actions={<NewScript creation={creation} />}
      />
      <AsyncBoundary>
        <Dashboard creation={creation} />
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

const Dashboard = (props: { creation: ScriptCreation }) => {
  const signal = usePageSignal();
  const clock = useNow();
  const { counts, scripts, loadedAt, refresh } = useHomeRefresh(signal);
  const actions = useRunActions(signal, refresh);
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
        actions={actions}
        creation={props.creation}
        now={Math.max(clock(), loadedAt())}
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
      class={[
        'grid min-w-0 content-start gap-1 @2xl:px-4 @2xl:first:ps-0 @2xl:last:pe-0',
        props.class,
      ]}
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
        <div class="text-xs text-base-content/70">{props.detail}</div>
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
      class="grid grid-cols-2 gap-x-6 gap-y-4 @2xl:grid-cols-5 @2xl:gap-x-0 @2xl:divide-x @2xl:divide-base-300"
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
    <fieldset
      class="flex min-w-0 flex-wrap gap-1"
      aria-label={t('home.filter')}
    >
      <For each={filters}>
        {(filter) => (
          <button
            type="button"
            class={[
              'btn btn-ghost btn-sm',
              props.filter === filter
                ? 'bg-base-300 text-base-content'
                : 'text-base-content/70',
            ]}
            aria-pressed={props.filter === filter ? 'true' : 'false'}
            onClick={() => props.onFilter(filter)}
          >
            {t(`home.filter.${filter}`)}
            <span class="tabular-nums text-base-content/70">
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
  actions: RunActions;
  creation: ScriptCreation;
  now: number;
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
        <ul class="min-w-0 divide-y divide-base-300 overflow-hidden rounded-box border border-base-300 bg-base-100">
          <For each={props.scripts} keyed={(script) => script.id}>
            {(script) => (
              <ScriptRow
                script={script()}
                actions={props.actions}
                creation={props.creation}
                now={props.now}
              />
            )}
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
    <div class="grid justify-items-center rounded-box border border-base-300 bg-base-100 pb-6">
      <EmptyState
        title={t(emptyMessages[props.filter])}
        hint={props.filter === 'all' ? t('scripts.emptyHint') : undefined}
      />
      <Show when={props.filter !== 'all'}>
        <button
          type="button"
          class="btn btn-ghost btn-sm"
          onClick={() => props.onReset()}
        >
          {t('home.filter.showAll')}
        </button>
      </Show>
    </div>
  );
};
