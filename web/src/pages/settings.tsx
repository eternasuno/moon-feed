import type { JSX } from '@solidjs/web';
import { createSignal, onCleanup, Show } from 'solid-js';
import { updateSettings } from '../api/client';
import type { Settings } from '../api/types';
import { AsyncBoundary, ErrorAlert } from '../components/feedback';
import {
  fieldError,
  formError,
  NumberField,
  TextField,
} from '../components/form-fields';
import { Icon } from '../components/icons';
import { PageHeader, Section } from '../components/page-header';
import { useToast } from '../components/toast';
import { formatBytes } from '../format';
import { useI18n } from '../i18n';
import { useSettings } from '../resources';

export const SettingsPage = () => {
  const { t } = useI18n();

  return (
    <section class="mx-auto max-w-4xl">
      <PageHeader
        title={t('settings.title')}
        subtitle={t('settings.subtitle')}
      />
      <AsyncBoundary>
        <LoadedSettings />
      </AsyncBoundary>
    </section>
  );
};

const LoadedSettings = () => {
  const settings = useSettings();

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

const useSettingsSave = () => {
  const { t } = useI18n();
  const toast = useToast();
  const [saved, setSaved] = createSignal<Settings>();
  const [saving, setSaving] = createSignal(false, { name: 'saving settings' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'settings error',
  });
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const submit: JSX.EventHandler<HTMLFormElement, SubmitEvent> = async (
    event
  ) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setSaving(true);
    setError(null);
    try {
      setSaved(await updateSettings(readSettings(data), controller.signal));
      toast.show(t('settings.saved'));
    } catch (failure) {
      if (!controller.signal.aborted) setError(failure);
    } finally {
      setSaving(false);
    }
  };

  return { saved, saving, error, setError, submit };
};

const SettingsForm = (props: { initial: Settings }) => {
  const { t } = useI18n();
  let formElement: HTMLFormElement | undefined;
  const form = useSettingsSave();
  const settings = () => form.saved() ?? props.initial;

  return (
    <form
      ref={formElement}
      class="grid gap-5"
      onSubmit={(event) => void form.submit(event)}
      onInput={() => form.setError(null)}
    >
      <Show when={formError(form.error(), formElement)}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
      <fieldset class="grid gap-5" disabled={form.saving()}>
        {/* Fields are uncontrolled; remount them when saved values arrive. */}
        <Show when={settings()} keyed>
          {(values) => (
            <>
              <GlobalSection settings={values.global} error={form.error()} />
              <ProcessingSection
                settings={values.global}
                error={form.error()}
              />
              <FetchSection settings={values.fetch} error={form.error()} />
            </>
          )}
        </Show>
      </fieldset>
      <div class="sticky bottom-0 flex justify-end rounded-box border border-base-300 bg-base-100/95 p-3 backdrop-blur">
        <button class="btn btn-primary" type="submit" disabled={form.saving()}>
          <Show when={form.saving()} fallback={<Icon name="save" />}>
            <span class="loading loading-spinner loading-sm" />
          </Show>
          {form.saving() ? t('settings.saving') : t('settings.save')}
        </button>
      </div>
    </form>
  );
};

const GlobalSection = (props: {
  settings: Settings['global'];
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <Section
      title={t('settings.global')}
      description={t('settings.globalHint')}
    >
      <div class="grid gap-4 sm:grid-cols-2">
        <NumberField
          name="global.min_fetch_interval_min"
          label={t('settings.min_fetch_interval_min')}
          hint={t('settings.min_fetch_interval_minHint')}
          unit={t('settings.unit.minutes')}
          value={props.settings.min_fetch_interval_min}
          min={15}
          required
          error={fieldError(props.error, 'global.min_fetch_interval_min')}
        />
        <NumberField
          name="global.default_fetch_interval_min"
          label={t('settings.default_fetch_interval_min')}
          hint={t('settings.default_fetch_interval_minHint')}
          unit={t('settings.unit.minutes')}
          value={props.settings.default_fetch_interval_min}
          min={15}
          required
          error={fieldError(props.error, 'global.default_fetch_interval_min')}
        />
      </div>
    </Section>
  );
};

const ProcessingSection = (props: {
  settings: Settings['global'];
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <Section
      title={t('settings.processing')}
      description={t('settings.processingHint')}
    >
      <div class="grid gap-4 sm:grid-cols-2">
        <NumberField
          name="global.default_retention"
          label={t('settings.default_retention')}
          hint={t('settings.default_retentionHint')}
          unit={t('settings.unit.items')}
          value={props.settings.default_retention}
          min={1}
          max={500}
          required
          error={fieldError(props.error, 'global.default_retention')}
        />
        <NumberField
          name="global.worker_concurrency"
          label={t('settings.worker_concurrency')}
          hint={t('settings.worker_concurrencyHint')}
          unit={t('settings.unit.workers')}
          value={props.settings.worker_concurrency}
          min={1}
          max={8}
          required
          error={fieldError(props.error, 'global.worker_concurrency')}
        />
      </div>
    </Section>
  );
};

const FetchSection = (props: {
  settings: Settings['fetch'];
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <Section title={t('settings.fetch')} description={t('settings.fetchHint')}>
      <TextField
        name="fetch.user_agent"
        label={t('settings.user_agent')}
        hint={t('settings.user_agentHint')}
        value={props.settings.user_agent}
        required
        error={fieldError(props.error, 'fetch.user_agent')}
      />
      <div class="grid gap-4 sm:grid-cols-2">
        <NumberField
          name="fetch.timeout_sec"
          label={t('settings.timeout_sec')}
          hint={t('settings.timeout_secHint')}
          unit={t('settings.unit.seconds')}
          value={props.settings.timeout_sec}
          min={1}
          max={110}
          required
          error={fieldError(props.error, 'fetch.timeout_sec')}
        />
        <MaxBodyField
          value={props.settings.max_body_bytes}
          error={props.error}
        />
      </div>
    </Section>
  );
};

const MaxBodyField = (props: { value: number; error: unknown }) => {
  const { t } = useI18n();
  const [bytes, setBytes] = createSignal(() => props.value, {
    name: 'max body bytes preview',
  });

  return (
    <div onInput={(event) => setBytes(readBytes(event.target, bytes()))}>
      <NumberField
        name="fetch.max_body_bytes"
        label={t('settings.max_body_bytes')}
        hint={t('settings.max_body_bytesHint', { size: formatBytes(bytes()) })}
        unit={t('settings.unit.bytes')}
        value={props.value}
        min={64 * 1024}
        max={20 * 1024 * 1024}
        required
        error={fieldError(props.error, 'fetch.max_body_bytes')}
      />
    </div>
  );
};

const readBytes = (target: EventTarget, fallback: number) => {
  if (!(target instanceof HTMLInputElement)) return fallback;

  const value = Number(target.value);

  return Number.isFinite(value) && value >= 0 ? value : fallback;
};
