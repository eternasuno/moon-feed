import { createSignal, createUniqueId } from 'solid-js';
import { useI18n } from '../i18n';
import { FieldError } from './form-fields';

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
};

type FieldState = {
  id: string;
  inherit: () => boolean;
  setInherit: (inherit: boolean) => void;
  text: () => string;
  setText: (text: string) => void;
};

/**
 * A number that either follows a global default or overrides it: the label
 * with the switch at its right, the input, then the description. The switch
 * comes before the input so it is reached first; while it is on, the input is
 * disabled (and so left out of the form data) and shows the global value.
 */
export const InheritableNumberField = (props: InheritableNumberFieldProps) => {
  const id = createUniqueId();
  const [inherit, setInherit] = createSignal(() => props.value === null, {
    name: 'follows global default',
  });
  // The override survives switching back to the global default and back.
  const [text, setText] = createSignal(
    () => (props.value === null ? '' : String(props.value)),
    { name: 'override text' }
  );
  const state: FieldState = {
    id,
    inherit,
    setInherit: (next) => {
      if (!next && text() === '') setText(String(props.global));
      setInherit(next);
    },
    text,
    setText,
  };

  return (
    <div class="grid min-w-0 gap-2">
      <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
        <FieldLabel {...props} state={state} />
        <InheritSwitch {...props} state={state} />
      </div>
      <FieldInput {...props} state={state} />
      <FieldError error={props.error} id={`${id}-error`} />
      <FieldDescription {...props} state={state} />
    </div>
  );
};

type LayoutProps = InheritableNumberFieldProps & { state: FieldState };

const FieldLabel = (props: LayoutProps) => (
  <label for={props.state.id} class="text-sm font-medium">
    {props.label}
  </label>
);

const FieldDescription = (props: LayoutProps) => {
  const { t } = useI18n();
  const range = () =>
    t('fields.range', {
      min: props.min,
      max: props.max,
      unit: props.unit,
    });

  return (
    <p id={`${props.state.id}-desc`} class="text-sm text-base-content/70">
      {props.description ? `${props.description} ${range()}` : range()}
    </p>
  );
};

const InheritSwitch = (props: LayoutProps) => {
  const { t } = useI18n();

  return (
    <label class="inline-flex cursor-pointer items-center gap-1.5 text-xs text-base-content/70 select-none">
      <input
        type="checkbox"
        role="switch"
        class="toggle toggle-primary toggle-xs"
        checked={props.state.inherit()}
        aria-checked={props.state.inherit() ? 'true' : 'false'}
        aria-label={t('fields.useGlobalNamed', { label: props.label })}
        aria-describedby={`${props.state.id}-global`}
        onChange={(event) =>
          props.state.setInherit(event.currentTarget.checked)
        }
      />
      {t('fields.useGlobal')}
      <span id={`${props.state.id}-global`} class="sr-only">
        {t('fields.globalValue', { value: props.global, unit: props.unit })}
      </span>
    </label>
  );
};

const FieldInput = (props: LayoutProps) => {
  const invalid = () => Boolean(props.error);
  const inherit = () => props.state.inherit();

  return (
    <div
      class={[
        'input w-full has-[:user-invalid]:input-error',
        { 'input-error': invalid() },
      ]}
    >
      <input
        id={props.state.id}
        name={props.name}
        type="number"
        inputmode="numeric"
        min={props.min}
        max={props.max}
        step={1}
        required={!inherit()}
        disabled={inherit()}
        value={inherit() ? String(props.global) : props.state.text()}
        class="tabular-nums"
        aria-invalid={invalid() ? 'true' : undefined}
        aria-describedby={
          invalid()
            ? `${props.state.id}-desc ${props.state.id}-error`
            : `${props.state.id}-desc`
        }
        onInput={(event) => props.state.setText(event.currentTarget.value)}
      />
      <span class="text-sm text-base-content/50">{props.unit}</span>
    </div>
  );
};
