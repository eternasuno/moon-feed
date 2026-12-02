import { createMemo, For, type ParentProps, Show } from 'solid-js';
import type { ScriptDetail, Subscription } from '../../api/types';
import { useI18n } from '../../i18n';
import { ErrorAlert } from '../feedback';
import { fieldError, NumberField, TextField } from '../form-fields';

export const ScriptSettings = (
  props: ParentProps<{
    script: ScriptDetail | null;
    subscriptions: Array<Subscription>;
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
      <NumberField
        name="interval_min"
        label={t('script.interval')}
        value={props.script?.interval_min ?? null}
        placeholder={t('script.defaultInterval')}
        unit={t('settings.unit.minutes')}
        min={1}
        required={props.script !== null}
        error={fieldError(props.error, 'interval_min')}
      />
      <SubscriptionSelection
        subscriptions={props.subscriptions}
        selected={props.script?.subscription_ids ?? []}
        error={fieldError(props.error, 'subscription_ids')}
      />
      {props.children}
    </fieldset>
  );
};

const SubscriptionSelection = (props: {
  subscriptions: Array<Subscription>;
  selected: Array<string>;
  error: unknown;
}) => {
  const { t } = useI18n();
  const selected = createMemo(() => new Set(props.selected), {
    name: 'saved subscription selection',
  });

  return (
    <fieldset class="fieldset min-w-0 sm:col-span-2">
      <legend class="fieldset-legend">{t('script.selection')}</legend>
      <Show
        when={props.subscriptions.length}
        fallback={<p>{t('subscriptions.empty')}</p>}
      >
        <div class="grid max-h-44 gap-2 overflow-y-auto p-1 sm:grid-cols-2">
          <For each={props.subscriptions}>
            {(subscription) => (
              <label class="flex items-start gap-2 wrap-anywhere">
                <input
                  type="checkbox"
                  class="checkbox checkbox-sm"
                  name="subscription_ids"
                  value={subscription.id}
                  defaultChecked={selected().has(subscription.id)}
                />
                {subscription.name}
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
