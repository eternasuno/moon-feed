import { createUniqueId, For, Show } from 'solid-js';
import type { Feed, ScriptDetail, Settings } from '../../api/types';
import { useI18n } from '../../i18n';
import { Card } from '../card';
import {
  LimitField,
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

export const ScriptSettings = (props: SettingsProps) => {
  const { t } = useI18n();

  return (
    <>
      <Card title={t('script.basics')}>
        <ScriptName
          initial={props.initial?.name ?? ''}
          error={settingsField(props.error) === 'name' ? props.error : null}
        />
        <FeedSelection
          feeds={props.feeds}
          selected={props.initial?.feed_ids ?? []}
          error={settingsField(props.error) === 'feed_ids' ? props.error : null}
        />
      </Card>
      <RunLimits
        initial={props.initial}
        defaults={props.defaults}
        error={props.error}
      />
    </>
  );
};

const ScriptName = (props: { initial: string; error: unknown }) => {
  const { t } = useI18n();
  const id = createUniqueId();

  return (
    <div class="grid gap-2">
      <label for={id} class="text-sm font-medium">
        {t('script.name')}
      </label>
      <input
        id={id}
        name="name"
        class={['input w-full', { 'input-error': Boolean(props.error) }]}
        defaultValue={props.initial}
        pattern={'.*\\S.*'}
        required
        aria-invalid={props.error ? 'true' : undefined}
        aria-describedby={props.error ? `${id}-error` : undefined}
      />
      <SettingsError id={`${id}-error`} error={props.error} />
    </div>
  );
};

const FeedSelection = (props: {
  feeds: Array<Feed>;
  selected: Array<string>;
  error: unknown;
}) => {
  const { t } = useI18n();
  const id = createUniqueId();

  return (
    <fieldset
      aria-describedby={props.error ? id : undefined}
      class="grid gap-2"
    >
      <legend class="mb-2 text-sm font-medium">{t('script.selection')}</legend>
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
        <div class="grid gap-2 sm:grid-cols-2">
          <For each={props.feeds}>
            {(feed) => (
              <label class="flex cursor-pointer items-start gap-3 rounded-field border border-base-300 p-3 text-sm transition-colors hover:bg-base-200 has-checked:border-primary/50 has-checked:bg-primary/5">
                <input
                  type="checkbox"
                  name="feed_ids"
                  value={feed.id}
                  class="checkbox checkbox-primary checkbox-sm shrink-0"
                  defaultChecked={props.selected.includes(feed.id)}
                  aria-invalid={props.error ? 'true' : undefined}
                  aria-describedby={props.error ? id : undefined}
                />
                <span class="min-w-0 wrap-anywhere">{feed.name}</span>
              </label>
            )}
          </For>
        </div>
      </Show>
      <SettingsError id={id} error={props.error} />
    </fieldset>
  );
};

const RunLimits = (
  props: Pick<SettingsProps, 'initial' | 'defaults' | 'error'>
) => {
  const { t } = useI18n();
  const errorFor = (field: SettingsField) =>
    settingsField(props.error) === field ? props.error : null;

  return (
    <Card title={t('script.limits')}>
      <div class="grid gap-x-6 gap-y-6 sm:grid-cols-2">
        <LimitField
          name="interval_min"
          label={t('script.interval')}
          value={props.initial?.interval_min ?? null}
          global={props.defaults.default_interval_min}
          unit={t('settings.unit.minutes')}
          min={15}
          max={525600}
          error={errorFor('interval_min')}
        />
        <LimitField
          name="timeout_sec"
          label={t('script.timeout')}
          value={props.initial?.timeout_sec ?? null}
          global={props.defaults.default_timeout_sec}
          unit={t('settings.unit.seconds')}
          min={30}
          max={3600}
          error={errorFor('timeout_sec')}
        />
        <StorageLimits {...props} />
      </div>
    </Card>
  );
};

const StorageLimits = (
  props: Pick<SettingsProps, 'initial' | 'defaults' | 'error'>
) => {
  const { t } = useI18n();
  const field = () => settingsField(props.error);

  return (
    <>
      <LimitField
        name="memory_mib"
        label={t('script.memory')}
        value={props.initial?.memory_mib ?? null}
        global={props.defaults.default_memory_mib}
        unit={t('settings.unit.mib')}
        min={16}
        max={1024}
        error={field() === 'memory_mib' ? props.error : null}
      />
      <LimitField
        name="cache_mib"
        label={t('script.cache')}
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
