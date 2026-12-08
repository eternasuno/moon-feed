import { createSignal, createUniqueId, Match, Show, Switch } from 'solid-js';
import { useI18n } from '../i18n';

type InheritableNumberFieldProps = {
  name: string;
  label: string;
  description?: string;
  unit: string;
  min: number;
  max: number;
  value: number | null;
  global: number;
  error?: unknown;
  /**
   * `row` puts the label beside the input, for settings lists; `stacked`
   * puts it above a full-width input, like the other fields of a form.
   */
  layout?: 'row' | 'stacked';
};

export const InheritableNumberField = (props: InheritableNumberFieldProps) => {
  const id = createUniqueId();
  const [text, setText] = createSignal(
    () => (props.value === null ? '' : String(props.value)),
    { name: 'inheritable field text' }
  );
  let input: HTMLInputElement | undefined;
  const restore = () => {
    if (!input) return;

    input.value = '';
    setText('');
    input.focus();
    input.dispatchEvent(new Event('input', { bubbles: true }));
  };

  return (
    <div
      class={
        props.layout === 'stacked'
          ? 'grid gap-2'
          : 'grid gap-3 py-4 sm:grid-cols-[1fr_15rem] sm:items-start'
      }
    >
      <FieldText {...props} id={id} />
      <div class="grid gap-1.5">
        <FieldInput
          {...props}
          id={id}
          custom={text() !== ''}
          inputRef={(element) => {
            input = element;
          }}
          onInput={setText}
        />
        <FieldStatus
          {...props}
          id={id}
          custom={text() !== ''}
          onRestore={restore}
        />
      </div>
    </div>
  );
};

const FieldText = (props: InheritableNumberFieldProps & { id: string }) => {
  const { t, locale } = useI18n();
  const range = () =>
    t('fields.range', {
      min: props.min.toLocaleString(locale()),
      max: props.max.toLocaleString(locale()),
      unit: props.unit,
    });

  const stacked = () => props.layout === 'stacked';

  // Stacked fields read like the other form fields: label, input, then the
  // description as a hint below it.
  return (
    <div class={stacked() ? 'contents' : 'min-w-0'}>
      <label for={props.id} class="text-sm font-medium">
        {props.label}
      </label>
      <p
        id={`${props.id}-desc`}
        class={[
          'text-sm',
          stacked()
            ? 'order-last text-base-content/70'
            : 'text-base-content/60',
        ]}
      >
        {props.description ? `${props.description} ${range()}` : range()}
      </p>
    </div>
  );
};

type FieldInputProps = InheritableNumberFieldProps & {
  id: string;
  custom: boolean;
  inputRef: (element: HTMLInputElement) => void;
  onInput: (text: string) => void;
};

const FieldInput = (props: FieldInputProps) => {
  const invalid = () => Boolean(props.error);

  return (
    <div
      class={[
        'input w-full has-[:user-invalid]:input-error',
        {
          'input-primary': props.custom && !invalid(),
          'input-error': invalid(),
        },
      ]}
    >
      <input
        ref={props.inputRef}
        id={props.id}
        name={props.name}
        type="number"
        inputmode="numeric"
        min={props.min}
        max={props.max}
        step={1}
        placeholder={String(props.global)}
        defaultValue={props.value === null ? '' : String(props.value)}
        class="tabular-nums"
        aria-invalid={invalid() ? 'true' : undefined}
        aria-describedby={`${props.id}-desc ${props.id}-${invalid() ? 'error' : 'status'}`}
        onInput={(event) => props.onInput(event.currentTarget.value)}
      />
      <span class="text-sm text-base-content/50">{props.unit}</span>
    </div>
  );
};

const FieldStatus = (
  props: InheritableNumberFieldProps & {
    id: string;
    custom: boolean;
    onRestore: () => void;
  }
) => {
  const { t, locale, translateError } = useI18n();
  const globalValue = () => ({
    value: props.global.toLocaleString(locale()),
    unit: props.unit,
  });

  return (
    <div class="flex min-h-5 flex-wrap items-center justify-between gap-x-2 text-xs">
      <Switch>
        <Match when={props.error}>
          {(error) => (
            <p
              id={`${props.id}-error`}
              role="alert"
              class="wrap-anywhere text-error"
            >
              {translateError(error())}
            </p>
          )}
        </Match>
        <Match when={props.custom}>
          <span
            id={`${props.id}-status`}
            class="badge badge-primary badge-soft badge-xs"
          >
            {t('fields.custom')}
          </span>
        </Match>
        <Match when>
          <span id={`${props.id}-status`} class="text-base-content/60">
            {t('fields.inherits', globalValue())}
          </span>
        </Match>
      </Switch>
      <Show when={props.custom}>
        <button
          type="button"
          class="link link-hover text-base-content/70"
          aria-label={t('fields.restoreNamed', { label: props.label })}
          onClick={props.onRestore}
        >
          {t('fields.restore', globalValue())}
        </button>
      </Show>
    </div>
  );
};
