import type { JSX } from '@solidjs/web';
import { createUniqueId, Show } from 'solid-js';
import { ApiError } from '../api/client';
import { useI18n } from '../i18n';

type FieldProps = {
  name: string;
  label: string;
  hint?: string;
  error?: unknown;
};

type FieldWithRange = FieldProps & { range?: string };

const Field = (
  props: FieldWithRange & { id: string; children: JSX.Element }
) => (
  <div class="fieldset min-w-0 gap-2 p-0">
    <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
      <label class="text-sm font-medium" for={props.id}>
        {props.label}
      </label>
      <Show when={props.range}>
        <span
          class="wrap-anywhere text-xs leading-snug text-base-content/70 tabular-nums"
          id={`${props.id}-range`}
        >
          {props.range}
        </span>
      </Show>
    </div>
    {props.children}
    <Show when={props.hint}>
      <p class="text-sm text-base-content/70" id={`${props.id}-hint`}>
        {props.hint}
      </p>
    </Show>
    <FieldError error={props.error} id={`${props.id}-error`} />
  </div>
);

export const FieldError = (props: { error: unknown; id: string }) => {
  const { translateError } = useI18n();

  return (
    <Show when={props.error}>
      {(error) => (
        <p class="wrap-anywhere text-sm text-error" id={props.id} role="alert">
          {translateError(error())}
        </p>
      )}
    </Show>
  );
};

const describedBy = (props: FieldWithRange, id: string, unit?: string) =>
  [
    unit,
    props.range && `${id}-range`,
    props.hint && `${id}-hint`,
    props.error && `${id}-error`,
  ]
    .filter(Boolean)
    .join(' ') || undefined;

export const TextField = (
  props: FieldProps & {
    value: string;
    type?: 'text' | 'url' | 'password';
    required?: boolean;
    pattern?: string;
    placeholder?: string;
    autocomplete?: string;
    onInput?: JSX.InputHTMLAttributes<HTMLInputElement>['onInput'];
  }
) => {
  const id = createUniqueId();

  return (
    <Field {...props} id={id}>
      <input
        class={[
          'input w-full user-invalid:input-error',
          { 'input-error': Boolean(props.error) },
        ]}
        id={id}
        name={props.name}
        type={props.type ?? 'text'}
        defaultValue={props.value}
        required={props.required}
        pattern={props.pattern}
        placeholder={props.placeholder}
        autocomplete={props.autocomplete}
        onInput={props.onInput}
        aria-invalid={props.error ? 'true' : undefined}
        aria-describedby={describedBy(props, id)}
      />
    </Field>
  );
};

export const NumberField = (
  props: FieldWithRange & {
    value: number | bigint | string;
    step?: string;
    unit: string;
    min?: number;
    max?: number;
    onInput?: JSX.InputHTMLAttributes<HTMLInputElement>['onInput'];
  }
) => {
  const id = createUniqueId();
  const unitId = `${id}-unit`;

  return (
    <Field {...props} id={id}>
      <div
        class={[
          'input w-full has-[:user-invalid]:input-error',
          { 'input-error': Boolean(props.error) },
        ]}
      >
        <input
          id={id}
          name={props.name}
          type="number"
          inputmode={props.step ? 'decimal' : 'numeric'}
          step={props.step}
          defaultValue={String(props.value)}
          min={props.min}
          max={props.max}
          onInput={props.onInput}
          required
          aria-invalid={props.error ? 'true' : undefined}
          aria-describedby={describedBy(props, id, unitId)}
        />
        <span id={unitId} class="text-sm text-base-content/70">
          {props.unit}
        </span>
      </div>
    </Field>
  );
};

/**
 * A missing entry (a disabled input following its global default) reads as
 * null. Callers validate enabled inputs, which are required, before reading.
 */
export const readOptionalNumber = (data: FormData, name: string) => {
  const value = data.get(name);

  return value === null ? null : Number(value);
};

export const fieldError = (error: unknown, name: string) =>
  error instanceof ApiError && error.field === name ? error : undefined;

export const formError = (error: unknown, form?: HTMLFormElement) => {
  const field = error instanceof ApiError ? error.field : undefined;

  return field && form?.elements.namedItem(field) ? undefined : error;
};
