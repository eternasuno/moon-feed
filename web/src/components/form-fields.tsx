import type { JSX } from '@solidjs/web';
import { createUniqueId, Show } from 'solid-js';
import { ApiError } from '../api/client';
import { useI18n } from '../i18n';

type FieldBase = {
  name: string;
  label: string;
  hint?: string;
  error?: unknown;
};

const FieldFrame = (
  props: FieldBase & {
    id: string;
    children: JSX.Element;
  }
) => {
  const { translateError } = useI18n();

  return (
    <div class="grid min-w-0 content-start gap-1.5">
      <label class="text-sm font-medium" for={props.id}>
        {props.label}
      </label>
      {props.children}
      <Show
        when={props.error}
        fallback={
          <Show when={props.hint}>
            <p class="text-xs text-base-content/60" id={`${props.id}-hint`}>
              {props.hint}
            </p>
          </Show>
        }
      >
        {(error) => (
          <p class="text-xs text-error" id={`${props.id}-error`} role="alert">
            {translateError(error())}
          </p>
        )}
      </Show>
    </div>
  );
};

const describedBy = (props: FieldBase, id: string) => {
  if (props.error) return `${id}-error`;

  return props.hint ? `${id}-hint` : undefined;
};

export const TextField = (
  props: FieldBase & {
    value: string;
    type?: 'text' | 'url';
    required?: boolean;
    placeholder?: string;
  }
) => {
  const id = createUniqueId();

  return (
    <FieldFrame {...props} id={id}>
      <input
        id={id}
        name={props.name}
        type={props.type ?? 'text'}
        class={['input w-full', { 'input-error': Boolean(props.error) }]}
        defaultValue={props.value}
        required={props.required}
        placeholder={props.placeholder}
        aria-invalid={props.error ? 'true' : undefined}
        aria-describedby={describedBy(props, id)}
      />
    </FieldFrame>
  );
};

export const TextAreaField = (props: FieldBase & { value: string }) => {
  const id = createUniqueId();

  return (
    <FieldFrame {...props} id={id}>
      <textarea
        id={id}
        name={props.name}
        rows={3}
        class={['textarea w-full', { 'textarea-error': Boolean(props.error) }]}
        defaultValue={props.value}
        aria-invalid={props.error ? 'true' : undefined}
        aria-describedby={describedBy(props, id)}
      />
    </FieldFrame>
  );
};

export const NumberField = (
  props: FieldBase & {
    value: number | null;
    unit: string;
    min?: number;
    max?: number;
    required?: boolean;
    placeholder?: string;
  }
) => {
  const id = createUniqueId();

  return (
    <FieldFrame {...props} id={id}>
      <div class={['input w-full', { 'input-error': Boolean(props.error) }]}>
        <input
          id={id}
          name={props.name}
          type="number"
          inputmode="numeric"
          defaultValue={props.value === null ? '' : String(props.value)}
          min={props.min}
          max={props.max}
          required={props.required}
          placeholder={props.placeholder}
          aria-invalid={props.error ? 'true' : undefined}
          aria-describedby={describedBy(props, id)}
        />
        <span class="text-sm text-base-content/60" aria-hidden="true">
          {props.unit}
        </span>
      </div>
    </FieldFrame>
  );
};

export const fieldError = (error: unknown, name: string) =>
  error instanceof Error && 'field' in error && error.field === name
    ? error
    : undefined;

export const formError = (error: unknown, form?: HTMLFormElement) => {
  const field = error instanceof ApiError ? error.field : undefined;

  return field && form?.elements.namedItem(field) ? undefined : error;
};
