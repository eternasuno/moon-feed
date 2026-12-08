import { createSignal, createUniqueId, Show } from 'solid-js';
import { ApiError } from '../../api/client';
import { useI18n } from '../../i18n';

export type SettingsField =
  | 'name'
  | 'feed_ids'
  | 'interval_min'
  | 'timeout_sec'
  | 'memory_mib'
  | 'cache_mib';

export const settingsField = (error: unknown): SettingsField | undefined => {
  const field = error instanceof ApiError ? error.field : undefined;
  switch (field) {
    case 'name':
    case 'feed_ids':
    case 'interval_min':
    case 'timeout_sec':
    case 'memory_mib':
    case 'cache_mib':
      return field;
  }
};

export const SettingsError = (props: { id: string; error: unknown }) => {
  const { translateError } = useI18n();

  return (
    <Show when={props.error}>
      <p id={props.id} class="text-sm text-error" role="alert">
        {translateError(props.error)}
      </p>
    </Show>
  );
};

type LimitProps = {
  name: Exclude<SettingsField, 'name' | 'feed_ids'>;
  label: string;
  value: number | null;
  global: number;
  unit: string;
  min: number;
  max: number;
  error: unknown;
};

export const LimitField = (props: LimitProps) => {
  const { t } = useI18n();
  const id = createUniqueId();
  const [inherits, setInherits] = createSignal(() => props.value === null, {
    name: 'script inherits limit',
  });
  const globalValue = () =>
    t('fields.globalValue', { value: props.global, unit: props.unit });

  return (
    <fieldset class="grid min-w-0 content-start gap-2">
      <legend id={`${id}-label`} class="mb-2 text-sm font-medium">
        {props.label}
      </legend>
      <label class="flex w-fit cursor-pointer flex-wrap items-center gap-x-2 gap-y-1 text-sm">
        <input
          type="checkbox"
          role="switch"
          class="toggle toggle-primary toggle-sm shrink-0"
          checked={inherits()}
          aria-checked={inherits() ? 'true' : 'false'}
          aria-labelledby={`${id}-label ${id}-global`}
          aria-describedby={`${id}-value${inherits() && props.error ? ` ${id}-error` : ''}`}
          aria-invalid={inherits() && props.error ? 'true' : undefined}
          data-field={props.name}
          onChange={(event) => setInherits(event.currentTarget.checked)}
        />
        <span id={`${id}-global`}>{t('fields.useGlobalDefault')}</span>
        <span id={`${id}-value`} class="text-base-content/60">
          {globalValue()}
        </span>
      </label>
      <LimitInput {...props} id={id} inherits={inherits()} />
      <SettingsError id={`${id}-error`} error={props.error} />
    </fieldset>
  );
};

const LimitInput = (props: LimitProps & { id: string; inherits: boolean }) => {
  const { locale } = useI18n();
  const range = () =>
    `${props.min.toLocaleString(locale())}–${props.max.toLocaleString(locale())} ${props.unit}`;

  return (
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <div class="input w-40 max-w-full" hidden={!props.inherits}>
        <input
          type="number"
          value={props.global}
          disabled
          aria-labelledby={`${props.id}-label`}
          aria-describedby={`${props.id}-range`}
        />
        <span class="text-sm text-base-content/60">{props.unit}</span>
      </div>
      <div
        class={[
          'input w-40 max-w-full has-[:user-invalid]:input-error',
          { 'input-error': Boolean(props.error) },
        ]}
        hidden={props.inherits}
      >
        <input
          name={props.name}
          type="number"
          inputmode="numeric"
          defaultValue={props.value ?? props.global}
          min={props.min}
          max={props.max}
          disabled={props.inherits}
          required
          aria-labelledby={`${props.id}-label`}
          aria-invalid={props.error ? 'true' : undefined}
          aria-describedby={`${props.id}-range${props.error ? ` ${props.id}-error` : ''}`}
        />
        <span class="text-sm text-base-content/60">{props.unit}</span>
      </div>
      <span
        id={`${props.id}-range`}
        class="text-xs text-base-content/60 tabular-nums wrap-anywhere"
      >
        {range()}
      </span>
    </div>
  );
};
