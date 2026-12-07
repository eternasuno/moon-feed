import {
  createMemo,
  createSignal,
  For,
  type ParentProps,
  Show,
} from 'solid-js';
import { list, stats } from '../api/scripts';
import type { ScriptSummary, Stats } from '../api/types';
import { AsyncBoundary, CopyButton, EmptyState } from '../components/feedback';
import { Icon } from '../components/icons';
import { RelativeTime } from '../components/time';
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
    <section class="@container grid min-w-0 gap-8">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-2xl font-semibold tracking-tight">{t('nav.home')}</h1>
        <NewScript />
      </header>
      <AsyncBoundary>
        <Dashboard />
      </AsyncBoundary>
    </section>
  );
};

const Dashboard = () => {
  const counts = createMemo(() => withAbort(stats), { name: 'home stats' });
  const scripts = createMemo(() => withAbort(list), { name: 'home scripts' });
  const [failedOnly, setFailedOnly] = createSignal(false, {
    name: 'failed scripts filter',
  });
  const visible = createMemo(
    () =>
      failedOnly()
        ? scripts().filter((script) => script.last_run?.status === 'failed')
        : scripts(),
    { name: 'visible scripts' }
  );

  return (
    <>
      <Overview
        counts={counts()}
        failedOnly={failedOnly()}
        onFilter={setFailedOnly}
      />
      <ScriptList scripts={visible()} failedOnly={failedOnly()} />
    </>
  );
};

const Stat = (
  props: ParentProps<{ label: string; value: number | string; class?: string }>
) => {
  const { locale } = useI18n();

  return (
    <div
      class={[
        'stats grid min-w-0 border border-base-300 bg-base-100',
        props.class,
      ]}
    >
      <div class="stat min-w-0 gap-1 px-3 py-3 @sm:px-4">
        <div class="stat-title whitespace-normal text-sm">{props.label}</div>
        <div class="stat-value wrap-anywhere whitespace-normal text-2xl tabular-nums @lg:text-3xl">
          {props.value.toLocaleString(locale())}
        </div>
        {props.children}
      </div>
    </div>
  );
};

const Overview = (props: {
  counts: Stats;
  failedOnly: boolean;
  onFilter: (checked: boolean) => void;
}) => {
  const { t, locale } = useI18n();
  const tokenUsage = () =>
    t('home.llmUsage', {
      used: props.counts.llm.tokens_today.toLocaleString(locale()),
      limit: props.counts.llm.daily_limit
        ? props.counts.llm.daily_limit.toLocaleString(locale())
        : t('home.unlimited'),
    });

  return (
    <section
      aria-label={t('home.stats')}
      class="grid grid-cols-2 gap-3 @2xl:grid-cols-4"
    >
      <Stat label={t('home.total')} value={props.counts.scripts.total} />
      <Stat
        label={t('home.succeeded')}
        value={props.counts.scripts.succeeded}
      />
      <FailureStat
        count={props.counts.scripts.failed}
        checked={props.failedOnly}
        onFilter={props.onFilter}
      />
      <Stat label={t('home.running')} value={props.counts.running} />
      <Stat label={t('home.feeds')} value={props.counts.feeds} />
      <Stat label={t('home.paused')} value={props.counts.scripts.paused} />
      <Stat
        class="col-span-2"
        label={t('home.llmTokens')}
        value={tokenUsage()}
      />
    </section>
  );
};

const FailureStat = (props: {
  count: number;
  checked: boolean;
  onFilter: (checked: boolean) => void;
}) => {
  const { t } = useI18n();

  return (
    <Stat
      label={t('home.failed')}
      value={props.count}
      class={props.checked ? 'border-error' : undefined}
    >
      <label class="stat-actions flex min-w-0 cursor-pointer items-start gap-2 text-sm whitespace-normal">
        <input
          type="checkbox"
          class="checkbox checkbox-error checkbox-xs mt-0.5 shrink-0"
          checked={props.checked}
          onChange={(event) => props.onFilter(event.currentTarget.checked)}
        />
        {t('home.failedOnly')}
      </label>
    </Stat>
  );
};

const ScriptList = (props: {
  scripts: Array<ScriptSummary>;
  failedOnly: boolean;
}) => {
  const { t } = useI18n();

  return (
    <section class="grid min-w-0 gap-3" aria-label={t('scripts.title')}>
      <h2 class="text-lg font-semibold">{t('scripts.title')}</h2>
      <Show
        when={props.scripts.length}
        fallback={<EmptyScripts failedOnly={props.failedOnly} />}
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

const EmptyScripts = (props: { failedOnly: boolean }) => {
  const { t } = useI18n();

  return (
    <div class="grid justify-items-center rounded-box border border-base-300 bg-base-100 pb-6">
      <EmptyState
        title={t(props.failedOnly ? 'scripts.noFailures' : 'scripts.empty')}
      />
      <NewScript />
    </div>
  );
};

const ScriptRow = (props: { script: ScriptSummary }) => {
  const { t } = useI18n();

  return (
    <li class="min-w-0 rounded-box border border-base-300 bg-base-100 px-4 py-3">
      <div class="flex items-start justify-between gap-3">
        <div class="grid min-w-0 gap-2 @2xl:flex @2xl:flex-wrap @2xl:items-center @2xl:gap-x-3">
          <a
            class="link link-hover wrap-anywhere font-semibold"
            href={`/scripts/${encodeURIComponent(props.script.id)}`}
          >
            {props.script.name}
          </a>
          <RunBadges script={props.script} />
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
      <RunDetails script={props.script} />
    </li>
  );
};

const runBadge = {
  running: 'badge-info',
  succeeded: 'badge-success',
  failed: 'badge-error',
  never: 'badge-ghost',
} as const;

const RunBadges = (props: { script: ScriptSummary }) => {
  const { t } = useI18n();
  const status = () => {
    if (props.script.state === 'running') return 'running';

    return props.script.last_run?.status ?? 'never';
  };

  return (
    <div class="flex flex-wrap gap-2">
      <span class={['badge badge-sm badge-soft', runBadge[status()]]}>
        {t(`scripts.status.${status()}`)}
      </span>
      <Show when={props.script.status === 'paused'}>
        <span class="badge badge-sm badge-outline">
          {t('scripts.status.paused')}
        </span>
      </Show>
    </div>
  );
};

const RunDetails = (props: { script: ScriptSummary }) => {
  const { t } = useI18n();
  const lastRun = () =>
    props.script.state === 'running'
      ? props.script.started_at
      : (props.script.last_run?.started_at ?? null);

  return (
    <dl class="mt-3 flex min-w-0 flex-wrap gap-x-6 gap-y-1 text-sm">
      <div class="flex flex-wrap gap-x-2">
        <dt class="text-base-content/70">{t('scripts.lastRun')}</dt>
        <dd>
          <RelativeTime value={lastRun()} />
        </dd>
      </div>
      <div class="flex flex-wrap gap-x-2">
        <dt class="text-base-content/70">{t('scripts.lastSuccess')}</dt>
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
  );
};
