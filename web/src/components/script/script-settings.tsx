import type { JSX } from '@solidjs/web';
import { createSignal, createUniqueId, For, Show } from 'solid-js';
import type { Feed, ScriptDetail, Settings } from '../../api/types';
import { useI18n } from '../../i18n';
import { InheritableNumberField } from '../inheritable-number-field';
import {
  SettingsError,
  type SettingsField,
  settingsField,
} from './settings-fields';

type SettingsProps = {
  initial: ScriptDetail | null;
  feeds: Array<Feed>;
  defaults: Settings;
  error: unknown;
};

type LimitsProps = Pick<SettingsProps, 'initial' | 'defaults' | 'error'>;

export const ScriptSettings = (props: SettingsProps) => (
  <div class="grid w-full max-w-3xl gap-5">
    <ScriptName
      initial={props.initial?.name ?? ''}
      error={settingsField(props.error) === 'name' ? props.error : null}
    />
    <FeedSelection
      feeds={props.feeds}
      selected={props.initial?.feed_ids ?? []}
      defaultMaxItems={props.defaults.default_max_items}
      error={settingsField(props.error) === 'feed_ids' ? props.error : null}
    />
    <RunLimits
      initial={props.initial}
      defaults={props.defaults}
      error={props.error}
    />
  </div>
);

const SettingsCard = (props: {
  title: string;
  aside?: JSX.Element;
  children: JSX.Element;
}) => (
  <section class="card card-border bg-base-100">
    <div class="card-body gap-4 p-6">
      <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <h2 class="card-title text-base">{props.title}</h2>
        {props.aside}
      </div>
      {props.children}
    </div>
  </section>
);

const ScriptName = (props: { initial: string; error: unknown }) => {
  const { t } = useI18n();
  const id = createUniqueId();

  return (
    <SettingsCard title={t('script.basics')}>
      <div class="grid gap-2">
        <label for={id} class="text-sm font-medium">
          {t('script.name')}
        </label>
        <input
          id={id}
          name="name"
          class={[
            'input w-full max-w-lg',
            { 'input-error': Boolean(props.error) },
          ]}
          defaultValue={props.initial}
          pattern={'.*\\S.*'}
          required
          aria-invalid={props.error ? 'true' : undefined}
          aria-describedby={props.error ? `${id}-error` : undefined}
        />
        <SettingsError id={`${id}-error`} error={props.error} />
      </div>
    </SettingsCard>
  );
};

type FeedSelectionProps = {
  feeds: Array<Feed>;
  selected: Array<string>;
  defaultMaxItems: number;
  error: unknown;
};

const countChecked = (fieldset: HTMLFieldSetElement) =>
  fieldset.querySelectorAll('input[name="feed_ids"]:checked').length;

const FeedSelection = (props: FeedSelectionProps) => {
  const { t, locale } = useI18n();
  const id = createUniqueId();
  const [count, setCount] = createSignal(
    () => props.feeds.filter((feed) => props.selected.includes(feed.id)).length,
    { name: 'selected feed count' }
  );
  const selected = () =>
    t('script.selected', {
      count: count().toLocaleString(locale()),
      total: props.feeds.length.toLocaleString(locale()),
    });

  return (
    <SettingsCard
      title={t('script.selection')}
      aside={
        <Show when={props.feeds.length}>
          <span class="text-sm text-base-content/60 tabular-nums">
            {selected()}
          </span>
        </Show>
      }
    >
      <fieldset
        aria-label={t('script.selection')}
        aria-describedby={props.error ? id : undefined}
        class="grid gap-2"
        onChange={(event) => setCount(countChecked(event.currentTarget))}
      >
        <Show
          when={props.feeds.length}
          fallback={
            <p
              class="text-sm text-base-content/70"
              tabindex={-1}
              data-field="feed_ids"
            >
              {t('script.noFeeds')}
            </p>
          }
        >
          <ul class="divide-y divide-base-300 rounded-box border border-base-300">
            <For each={props.feeds}>
              {(feed) => (
                <FeedOption
                  feed={feed}
                  checked={props.selected.includes(feed.id)}
                  defaultMaxItems={props.defaultMaxItems}
                  errorId={props.error ? id : undefined}
                />
              )}
            </For>
          </ul>
        </Show>
        <SettingsError id={id} error={props.error} />
      </fieldset>
    </SettingsCard>
  );
};

const FeedOption = (props: {
  feed: Feed;
  checked: boolean;
  defaultMaxItems: number;
  errorId?: string;
}) => {
  const { t, locale } = useI18n();
  const id = createUniqueId();
  const items = () =>
    (props.feed.max_items ?? props.defaultMaxItems).toLocaleString(locale());

  return (
    <li>
      <label class="flex cursor-pointer items-center gap-3 px-4 py-3 text-sm">
        <input
          type="checkbox"
          name="feed_ids"
          value={props.feed.id}
          class="checkbox checkbox-primary checkbox-sm shrink-0"
          defaultChecked={props.checked}
          aria-labelledby={`${id}-name`}
          aria-invalid={props.errorId ? 'true' : undefined}
          aria-describedby={[`${id}-url ${id}-items`, props.errorId]
            .filter(Boolean)
            .join(' ')}
        />
        <span class="grid min-w-0 flex-1">
          <span id={`${id}-name`} class="wrap-anywhere font-medium">
            {props.feed.name}
          </span>
          <span
            id={`${id}-url`}
            class="truncate font-mono text-xs text-base-content/60"
          >
            {props.feed.url}
          </span>
        </span>
        <span
          id={`${id}-items`}
          class="shrink-0 text-xs text-base-content/60 tabular-nums"
        >
          {t('feeds.itemCount', { count: items() })}
        </span>
      </label>
    </li>
  );
};

const RunLimits = (props: LimitsProps) => {
  const { t } = useI18n();
  const errorFor = (field: SettingsField) =>
    settingsField(props.error) === field ? props.error : null;

  return (
    <SettingsCard title={t('script.limits')}>
      <p class="-mt-2 text-sm text-base-content/60">
        {t('script.limits.hint')}
      </p>
      <div class="divide-y divide-base-300">
        <InheritableNumberField
          name="interval_min"
          label={t('script.interval')}
          description={t('script.interval.hint')}
          value={props.initial?.interval_min ?? null}
          global={props.defaults.default_interval_min}
          unit={t('settings.unit.minutes')}
          min={15}
          max={525600}
          error={errorFor('interval_min')}
        />
        <InheritableNumberField
          name="timeout_sec"
          label={t('script.timeout')}
          description={t('script.timeout.hint')}
          value={props.initial?.timeout_sec ?? null}
          global={props.defaults.default_timeout_sec}
          unit={t('settings.unit.seconds')}
          min={30}
          max={3600}
          error={errorFor('timeout_sec')}
        />
        <StorageLimits {...props} />
      </div>
    </SettingsCard>
  );
};

const StorageLimits = (props: LimitsProps) => {
  const { t } = useI18n();
  const field = () => settingsField(props.error);

  return (
    <>
      <InheritableNumberField
        name="memory_mib"
        label={t('script.memory')}
        description={t('script.memory.hint')}
        value={props.initial?.memory_mib ?? null}
        global={props.defaults.default_memory_mib}
        unit={t('settings.unit.mib')}
        min={16}
        max={1024}
        error={field() === 'memory_mib' ? props.error : null}
      />
      <InheritableNumberField
        name="cache_mib"
        label={t('script.cache')}
        description={t('script.cache.hint')}
        value={props.initial?.cache_mib ?? null}
        global={props.defaults.default_cache_mib}
        unit={t('settings.unit.mib')}
        min={1}
        max={1024}
        error={field() === 'cache_mib' ? props.error : null}
      />
    </>
  );
};
