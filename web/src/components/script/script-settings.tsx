import { createMemo, For, type ParentProps, Show } from 'solid-js';
import type { Feed, ScriptDetail, Settings } from '../../api/types';
import { useI18n } from '../../i18n';
import { ErrorAlert } from '../feedback';
import { fieldError, OverridableNumberField, TextField } from '../form-fields';

export const ScriptSettings = (
  props: ParentProps<{
    script: ScriptDetail | null;
    feeds: Array<Feed>;
    defaults: Settings;
    error: unknown;
    saving: boolean;
  }>
) => {
  const { t } = useI18n();

  return (
    <fieldset
      disabled={props.saving}
      class="fieldset grid gap-3 rounded-box border border-base-300 bg-base-100 p-4 sm:grid-cols-2"
    >
      <legend class="fieldset-legend">{t('script.settings')}</legend>
      <TextField
        name="name"
        label={t('script.name')}
        value={props.script?.name ?? ''}
        error={fieldError(props.error, 'name')}
        required
      />
      <ScriptScheduleFields
        script={props.script}
        defaults={props.defaults}
        error={props.error}
      />
      <ScriptLimitFields
        script={props.script}
        defaults={props.defaults}
        error={props.error}
      />
      <FeedSelection
        feeds={props.feeds}
        selected={props.script?.feed_ids ?? []}
        error={fieldError(props.error, 'feed_ids')}
      />
      {props.children}
    </fieldset>
  );
};

type LimitProps = {
  script: ScriptDetail | null;
  defaults: Settings;
  error: unknown;
};

const ScriptScheduleFields = (props: LimitProps) => {
  const { t } = useI18n();

  return (
    <OverridableNumberField
      name="interval_min"
      label={t('script.interval')}
      value={props.script?.interval_min ?? null}
      global={props.defaults.default_interval_min}
      unit={t('settings.unit.minutes')}
      min={15}
      max={525600}
      error={fieldError(props.error, 'interval_min')}
    />
  );
};

const ScriptLimitFields = (props: LimitProps) => {
  const { t } = useI18n();

  return (
    <>
      <OverridableNumberField
        name="timeout_sec"
        label={t('script.timeout')}
        value={props.script?.timeout_sec ?? null}
        global={props.defaults.default_timeout_sec}
        unit={t('settings.unit.seconds')}
        min={30}
        max={3600}
        error={fieldError(props.error, 'timeout_sec')}
      />
      <OverridableNumberField
        name="memory_mib"
        label={t('script.memory')}
        value={props.script?.memory_mib ?? null}
        global={props.defaults.default_memory_mib}
        unit={t('settings.unit.mib')}
        min={16}
        max={1024}
        error={fieldError(props.error, 'memory_mib')}
      />
      <OverridableNumberField
        name="cache_mib"
        label={t('script.cache')}
        value={props.script?.cache_mib ?? null}
        global={props.defaults.default_cache_mib}
        unit={t('settings.unit.mib')}
        min={1}
        max={1024}
        error={fieldError(props.error, 'cache_mib')}
      />
    </>
  );
};

const FeedSelection = (props: {
  feeds: Array<Feed>;
  selected: Array<string>;
  error: unknown;
}) => {
  const { t } = useI18n();
  const selected = createMemo(() => new Set(props.selected), {
    name: 'saved feed selection',
  });

  return (
    <fieldset class="fieldset min-w-0 sm:col-span-2">
      <legend class="fieldset-legend">{t('script.selection')}</legend>
      <Show when={props.feeds.length} fallback={<p>{t('feeds.empty')}</p>}>
        <div class="grid max-h-44 gap-2 overflow-y-auto p-1 sm:grid-cols-2">
          <For each={props.feeds}>
            {(feed) => (
              <label class="flex items-start gap-2 wrap-anywhere">
                <input
                  type="checkbox"
                  class="checkbox checkbox-sm"
                  name="feed_ids"
                  value={feed.id}
                  defaultChecked={selected().has(feed.id)}
                />
                {feed.name}
              </label>
            )}
          </For>
        </div>
      </Show>
      <Show when={props.error}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
    </fieldset>
  );
};
