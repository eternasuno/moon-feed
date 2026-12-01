import { createEffect, createUniqueId, For, Show } from 'solid-js';
import type { ApiError } from '../../api';
import { type MessageKey, useI18n } from '../../i18n';
import type { Channel, FeedInput, Settings } from '../../types';

export const channelFields = [
  { key: 'title', label: 'feeds.channelTitle' },
  { key: 'description', label: 'feeds.channelDescription', multiline: true },
  { key: 'link', label: 'feeds.channelLink', type: 'url' },
  { key: 'language', label: 'feeds.channelLanguage' },
  { key: 'image', label: 'feeds.channelImage', type: 'url' },
] as const satisfies ReadonlyArray<{
  key: keyof Channel;
  label: MessageKey;
  type?: 'url';
  multiline?: boolean;
}>;

type FieldProps = {
  name: string;
  label: MessageKey;
  value: string | number | null;
  error?: ApiError;
  type?: 'url' | 'number';
  multiline?: boolean;
  required?: boolean;
  placeholder?: string;
};

export const FeedField = (props: FieldProps) => {
  const { t, translateError } = useI18n();
  const id = createUniqueId();
  const invalid = () => props.error?.field === props.name;
  let control: HTMLInputElement | HTMLTextAreaElement | undefined;
  createEffect(
    () => props.value,
    (value) => {
      if (control) control.value = String(value ?? '');
    }
  );
  const attributes = () => ({
    id,
    name: props.name,
    'aria-invalid': invalid() ? ('true' as const) : undefined,
    'aria-describedby': invalid() ? `${id}-error` : undefined,
  });

  return (
    <div class="grid gap-1.5">
      <label class="text-sm font-medium" for={id}>
        {t(props.label)}
      </label>
      <Show
        when={props.multiline}
        fallback={
          <input
            {...attributes()}
            ref={(element) => {
              control = element;
            }}
            class={['input w-full', { 'input-error': invalid() }]}
            type={props.type ?? 'text'}
            required={props.required}
            placeholder={props.placeholder}
          />
        }
      >
        <textarea
          {...attributes()}
          ref={(element) => {
            control = element;
          }}
          class={['textarea w-full', { 'textarea-error': invalid() }]}
        />
      </Show>
      <Show when={invalid() && props.error}>
        {(error) => (
          <p class="text-sm text-error" id={`${id}-error`} role="alert">
            {translateError(error())}
          </p>
        )}
      </Show>
    </div>
  );
};

export const ChannelFields = (props: {
  channel: Channel;
  error?: ApiError;
}) => {
  const { t } = useI18n();

  return (
    <fieldset class="grid gap-4 rounded-box border border-base-300 p-4 sm:grid-cols-2">
      <legend class="px-1 font-semibold">{t('feeds.channel')}</legend>
      <For each={channelFields}>
        {(field) => (
          <FeedField
            name={`channel.${field.key}`}
            label={field.label}
            value={props.channel[field.key]}
            error={props.error}
            type={'type' in field ? field.type : undefined}
            multiline={'multiline' in field}
          />
        )}
      </For>
    </fieldset>
  );
};

export const OptionFields = (props: {
  options: FeedInput['options'];
  defaults: Settings['global'];
  error?: ApiError;
}) => {
  const { t } = useI18n();

  return (
    <fieldset class="grid gap-4 rounded-box border border-base-300 p-4 sm:grid-cols-2">
      <legend class="px-1 font-semibold">{t('feeds.options')}</legend>
      <FeedField
        name="options.fetch_interval_min"
        label="feeds.interval"
        type="number"
        value={props.options.fetch_interval_min}
        error={props.error}
        placeholder={t('feeds.defaultValue', {
          value: props.defaults.default_fetch_interval_min,
        })}
      />
      <FeedField
        name="options.max_items"
        label="feeds.retention"
        type="number"
        value={props.options.max_items}
        error={props.error}
        placeholder={t('feeds.defaultValue', {
          value: props.defaults.default_retention,
        })}
      />
    </fieldset>
  );
};
