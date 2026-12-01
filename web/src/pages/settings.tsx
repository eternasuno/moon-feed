import type { JSX } from '@solidjs/web';
import {
  createEffect,
  createMemo,
  createSignal,
  Errored,
  Loading,
  onCleanup,
  Show,
} from 'solid-js';
import { ApiError, getSettings, updateSettings } from '../api';
import { LoadError, LoadingStatus } from '../components/layout';
import { type MessageKey, useI18n } from '../i18n';
import type { Settings } from '../types';

export const SettingsPage = () => {
  const { t } = useI18n();

  return (
    <section class="mx-auto max-w-2xl">
      <h1 class="mb-6 text-3xl font-semibold tracking-tight">
        {t('settings.title')}
      </h1>
      <Errored
        fallback={(error, reset) => <LoadError error={error()} retry={reset} />}
      >
        <Loading fallback={<LoadingStatus />}>
          <LoadedSettings />
        </Loading>
      </Errored>
    </section>
  );
};

const LoadedSettings = () => {
  const settings = createMemo(
    () => {
      const controller = new AbortController();
      onCleanup(() => controller.abort());

      return getSettings(controller.signal);
    },
    { name: 'settings' }
  );

  return <SettingsForm initial={settings()} />;
};

const readSettings = (data: FormData): Settings => ({
  global: {
    worker_concurrency: Number(data.get('global.worker_concurrency')),
    min_fetch_interval_min: Number(data.get('global.min_fetch_interval_min')),
    default_fetch_interval_min: Number(
      data.get('global.default_fetch_interval_min')
    ),
    default_retention: Number(data.get('global.default_retention')),
  },
  fetch: {
    user_agent: String(data.get('fetch.user_agent')),
    timeout_sec: Number(data.get('fetch.timeout_sec')),
    max_body_bytes: Number(data.get('fetch.max_body_bytes')),
  },
});

type SaveResult =
  | { status: 'idle' | 'saving' | 'saved' }
  | { status: 'error'; error: unknown; field?: string };

const SettingsForm = (props: { initial: Settings }) => {
  const { t, translateError } = useI18n();
  const [saved, setSaved] = createSignal<Settings | undefined>(undefined, {
    name: 'saved settings',
  });
  const [result, setResult] = createSignal<SaveResult>(
    { status: 'idle' },
    { name: 'settings save result' }
  );
  const controller = new AbortController();
  onCleanup(() => controller.abort());

  const submit = async (
    event: Parameters<JSX.EventHandler<HTMLFormElement, SubmitEvent>>[0]
  ) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setResult({ status: 'saving' });
    try {
      setSaved(await updateSettings(readSettings(data), controller.signal));
      setResult({ status: 'saved' });
    } catch (error) {
      if (!controller.signal.aborted) {
        const field =
          error instanceof ApiError && error.field && data.has(error.field)
            ? error.field
            : undefined;
        setResult({ status: 'error', error, field });
      }
    }
  };

  return (
    <form
      class="grid gap-5"
      onSubmit={(event) => void submit(event)}
      onInput={() => setResult({ status: 'idle' })}
    >
      <Show when={saved() ?? props.initial} keyed>
        {(settings) => <SettingsFields settings={settings} result={result()} />}
      </Show>
      <div class="flex flex-wrap items-center gap-3">
        <button
          class="btn btn-primary"
          type="submit"
          disabled={result().status === 'saving'}
        >
          {result().status === 'saving'
            ? t('settings.saving')
            : t('settings.save')}
        </button>
        <Show when={result().status === 'saved'}>
          <p class="alert alert-success w-auto" role="status">
            {t('settings.saved')}
          </p>
        </Show>
        <Show when={globalError(result())}>
          {(error) => (
            <p class="alert alert-error" role="alert">
              {translateError(error().error)}
            </p>
          )}
        </Show>
      </div>
    </form>
  );
};

const globalError = (result: SaveResult) =>
  result.status === 'error' && !result.field ? result : undefined;

type SettingsFieldsProps = { settings: Settings; result: SaveResult };

const SettingsFields = (props: SettingsFieldsProps) => (
  <>
    <GlobalFields settings={props.settings} result={props.result} />
    <FetchFields settings={props.settings} result={props.result} />
  </>
);

const GlobalFields = (props: SettingsFieldsProps) => {
  const { t } = useI18n();

  return (
    <fieldset
      class="fieldset rounded-box border border-base-300 bg-base-100 px-4 pb-4"
      disabled={props.result.status === 'saving'}
    >
      <legend class="fieldset-legend text-base">{t('settings.global')}</legend>
      <SettingField
        name="global.worker_concurrency"
        label="settings.worker_concurrency"
        value={props.settings.global.worker_concurrency}
        min={1}
        max={8}
        result={props.result}
      />
      <SettingField
        name="global.min_fetch_interval_min"
        label="settings.min_fetch_interval_min"
        value={props.settings.global.min_fetch_interval_min}
        min={15}
        result={props.result}
      />
      <SettingField
        name="global.default_fetch_interval_min"
        label="settings.default_fetch_interval_min"
        value={props.settings.global.default_fetch_interval_min}
        min={15}
        result={props.result}
      />
      <SettingField
        name="global.default_retention"
        label="settings.default_retention"
        value={props.settings.global.default_retention}
        min={1}
        max={500}
        result={props.result}
      />
    </fieldset>
  );
};

const FetchFields = (props: SettingsFieldsProps) => {
  const { t } = useI18n();

  return (
    <fieldset
      class="fieldset rounded-box border border-base-300 bg-base-100 px-4 pb-4"
      disabled={props.result.status === 'saving'}
    >
      <legend class="fieldset-legend text-base">{t('settings.fetch')}</legend>
      <SettingField
        name="fetch.user_agent"
        label="settings.user_agent"
        value={props.settings.fetch.user_agent}
        result={props.result}
      />
      <SettingField
        name="fetch.timeout_sec"
        label="settings.timeout_sec"
        value={props.settings.fetch.timeout_sec}
        min={1}
        max={110}
        result={props.result}
      />
      <SettingField
        name="fetch.max_body_bytes"
        label="settings.max_body_bytes"
        value={props.settings.fetch.max_body_bytes}
        min={64 * 1024}
        max={20 * 1024 * 1024}
        result={props.result}
      />
    </fieldset>
  );
};

type SettingFieldProps = {
  name: string;
  label: MessageKey;
  value: number | string;
  min?: number;
  max?: number;
  result: SaveResult;
};

const SettingField = (props: SettingFieldProps) => {
  const { t, translateError } = useI18n();
  const fieldError = () => {
    const result = props.result;

    return result.status === 'error' && result.field === props.name
      ? result
      : undefined;
  };
  const errorId = () => `${props.name}-error`;
  let input: HTMLInputElement | undefined;
  createEffect(
    () => String(props.value),
    (value) => {
      if (input) {
        input.value = value;
      }
    },
    { name: 'initial settings field value' }
  );

  return (
    <div class="grid gap-1 py-1">
      <label for={props.name} class="text-sm font-medium">
        {t(props.label)}
      </label>
      <input
        id={props.name}
        name={props.name}
        type={typeof props.value === 'number' ? 'number' : 'text'}
        class={['input w-full', { 'input-error': Boolean(fieldError()) }]}
        required
        ref={input}
        min={props.min}
        max={props.max}
        aria-invalid={fieldError() ? 'true' : undefined}
        aria-describedby={fieldError() ? errorId() : undefined}
      />
      <Show when={fieldError()}>
        {(result) => (
          <p class="text-sm text-error" id={errorId()} role="alert">
            {translateError(result().error)}
          </p>
        )}
      </Show>
    </div>
  );
};
