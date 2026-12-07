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
    <fieldset class="grid content-start gap-3 rounded-box border border-base-300 p-4">
      <legend id={`${id}-label`} class="px-1 text-sm font-semibold">
        {props.label}
      </legend>
      <label class="flex cursor-pointer flex-wrap items-center gap-x-3 gap-y-1 text-sm">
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
        <span id={`${id}-value`} class="text-xs text-base-content/70">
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
    <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
      <input
        type="number"
        class="input input-sm w-36 max-w-full"
        value={props.global}
        disabled
        hidden={!props.inherits}
        aria-labelledby={`${props.id}-label`}
        aria-describedby={`${props.id}-range`}
      />
      <input
        name={props.name}
        type="number"
        class={[
          'input input-sm w-36 max-w-full',
          { 'input-error': Boolean(props.error) },
        ]}
        defaultValue={props.value ?? props.global}
        min={props.min}
        max={props.max}
        disabled={props.inherits}
        hidden={props.inherits}
        required
        aria-labelledby={`${props.id}-label`}
        aria-invalid={props.error ? 'true' : undefined}
        aria-describedby={`${props.id}-range${props.error ? ` ${props.id}-error` : ''}`}
      />
      <span
        id={`${props.id}-range`}
        class="wrap-anywhere text-xs leading-snug text-base-content/70 tabular-nums"
      >
        {range()}
      </span>
    </div>
  );
};
