import type { JSX } from '@solidjs/web';
import { createSignal, createUniqueId, Show } from 'solid-js';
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
  return (
    <div class="grid min-w-0 content-start gap-1.5">
      <label class="text-sm font-medium" for={props.id}>
        {props.label}
      </label>
      {props.children}
      <FieldMessage {...props} />
    </div>
  );
};

const FieldMessage = (props: FieldBase & { id: string }) => {
  const { translateError } = useI18n();

  return (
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
  );
};

const describedBy = (props: FieldBase, id: string) => {
  if (props.error) return `${id}-error`;

  return props.hint ? `${id}-hint` : undefined;
};

export const TextField = (
  props: FieldBase & {
    value: string;
    type?: 'text' | 'url' | 'password';
    required?: boolean;
    placeholder?: string;
    autocomplete?: string;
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
        autocomplete={props.autocomplete}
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
          aria-describedby={[`${id}-unit`, describedBy(props, id)]
            .filter(Boolean)
            .join(' ')}
        />
        <span id={`${id}-unit`} class="text-sm text-base-content/60">
          {props.unit}
        </span>
      </div>
    </FieldFrame>
  );
};

/**
 * A number that either follows a global setting (submits nothing) or
 * overrides it. The number input stays mounted so a typed value survives
 * toggling.
 */
export const OverridableNumberField = (
  props: FieldBase & {
    value: number | null;
    global: number;
    unit: string;
    min?: number;
    max?: number;
  }
) => {
  const { t } = useI18n();
  const id = createUniqueId();
  const [following, setFollowing] = createSignal(() => props.value === null, {
    name: `${props.name} follows global`,
  });
  let input: HTMLInputElement | undefined;
  const toggle = (checked: boolean) => {
    setFollowing(checked);
    if (!checked && input && input.value === '') {
      input.value = String(props.global);
    }
  };

  return (
    <fieldset class="fieldset min-w-0 content-start gap-1.5 py-0">
      <legend class="fieldset-legend pt-0 text-sm font-medium">
        {props.label}
      </legend>
      <label class="label w-fit cursor-pointer gap-2 text-sm text-base-content">
        <input
          type="checkbox"
          class="toggle toggle-sm toggle-primary"
          checked={following()}
          onChange={(event) => toggle(event.currentTarget.checked)}
        />
        {t('fields.useGlobal', { value: props.global, unit: props.unit })}
      </label>
      <div
        class={['input w-full', { 'input-error': Boolean(props.error) }]}
        hidden={following()}
      >
        <input
          ref={input}
          id={id}
          name={props.name}
          type="number"
          inputmode="numeric"
          aria-label={props.label}
          defaultValue={props.value === null ? '' : String(props.value)}
          min={props.min}
          max={props.max}
          required
          disabled={following()}
          aria-invalid={props.error ? 'true' : undefined}
          aria-describedby={[`${id}-unit`, describedBy(props, id)]
            .filter(Boolean)
            .join(' ')}
        />
        <span id={`${id}-unit`} class="text-sm text-base-content/60">
          {props.unit}
        </span>
      </div>
      <FieldMessage {...props} id={id} />
    </fieldset>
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
