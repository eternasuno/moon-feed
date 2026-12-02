import type { JSX } from '@solidjs/web';
import { createSignal, onCleanup, Show } from 'solid-js';
import { updateSettings } from '../api/client';
import type { Settings, SettingsUpdate } from '../api/types';
import {
  BrowserlessSection,
  readBrowserlessToken,
} from '../components/browserless-settings';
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

const mib = 1024 * 1024;

const readSettings = (data: FormData): SettingsUpdate => ({
  concurrency: Number(data.get('concurrency')),
  min_interval_min: Number(data.get('min_interval_min')),
  default_interval_min: Number(data.get('default_interval_min')),
  default_max_items: Number(data.get('default_max_items')),
  run_deadline_sec: Number(data.get('run_deadline_sec')),
  max_input_bytes: Number(data.get('max_input_bytes')),
  max_output_bytes: Number(data.get('max_output_bytes')),
  user_agent: String(data.get('user_agent')),
  fetch_timeout_sec: Number(data.get('fetch_timeout_sec')),
  max_body_bytes: Number(data.get('max_body_bytes')),
  cache_max_entry_bytes: Number(data.get('cache_max_entry_bytes')),
  cache_max_entries: Number(data.get('cache_max_entries')),
  cache_max_total_bytes: Number(data.get('cache_max_total_bytes')),
  browserless_endpoint: String(data.get('browserless_endpoint')).trim(),
  browserless_token: readBrowserlessToken(data),
});

const useSettingsSave = () => {
  const { t } = useI18n();
  const toast = useToast();
  const [saved, setSaved] = createSignal<Settings | undefined>(undefined, {
    name: 'saved settings',
  });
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
    if (saving()) return;

    const data = new FormData(event.currentTarget);
    setSaving(true);
    setError(null);
    try {
      const values = await updateSettings(
        readSettings(data),
        controller.signal
      );
      if (controller.signal.aborted) return;

      setSaved(values);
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
              <GlobalSection settings={values} error={form.error()} />
              <FetchSection settings={values} error={form.error()} />
              <CacheSection settings={values} error={form.error()} />
              <BrowserlessSection settings={values} error={form.error()} />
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

type SectionProps = { settings: Settings; error: unknown };

type NumericSetting = {
  [Key in keyof Settings]: Settings[Key] extends number ? Key : never;
}[keyof Settings];

const SettingNumber = (
  props: SectionProps & {
    name: NumericSetting;
    unit: 'minutes' | 'seconds' | 'items' | 'bytes' | 'workers' | 'entries';
    min: number;
    max?: number;
  }
) => {
  const { t } = useI18n();

  return (
    <NumberField
      name={props.name}
      label={t(`settings.${props.name}`)}
      unit={t(`settings.unit.${props.unit}`)}
      value={props.settings[props.name]}
      min={props.min}
      max={props.max}
      required
      error={fieldError(props.error, props.name)}
    />
  );
};

const GlobalSection = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <Section
      title={t('settings.global')}
      description={t('settings.globalHint')}
    >
      <div class="grid gap-4 sm:grid-cols-2">
        <SettingNumber
          settings={props.settings}
          error={props.error}
          name="concurrency"
          unit="workers"
          min={1}
          max={8}
        />
        <SettingNumber
          settings={props.settings}
          error={props.error}
          name="min_interval_min"
          unit="minutes"
          min={1}
        />
        <SettingNumber
          settings={props.settings}
          error={props.error}
          name="default_interval_min"
          unit="minutes"
          min={1}
        />
        <SettingNumber
          settings={props.settings}
          error={props.error}
          name="default_max_items"
          unit="items"
          min={1}
          max={500}
        />
        <ScriptLimits settings={props.settings} error={props.error} />
      </div>
    </Section>
  );
};

const ScriptLimits = (props: SectionProps) => (
  <>
    <SettingNumber
      settings={props.settings}
      error={props.error}
      name="run_deadline_sec"
      unit="seconds"
      min={30}
      max={3600}
    />
    <SettingNumber
      settings={props.settings}
      error={props.error}
      name="max_input_bytes"
      unit="bytes"
      min={mib}
      max={256 * mib}
    />
    <SettingNumber
      settings={props.settings}
      error={props.error}
      name="max_output_bytes"
      unit="bytes"
      min={mib}
      max={256 * mib}
    />
  </>
);

const FetchSection = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <Section title={t('settings.fetch')} description={t('settings.fetchHint')}>
      <TextField
        name="user_agent"
        label={t('settings.user_agent')}
        value={props.settings.user_agent}
        required
        error={fieldError(props.error, 'user_agent')}
      />
      <div class="grid gap-4 sm:grid-cols-2">
        <SettingNumber
          settings={props.settings}
          error={props.error}
          name="fetch_timeout_sec"
          unit="seconds"
          min={1}
          max={300}
        />
        <MaxBodyField
          value={props.settings.max_body_bytes}
          error={props.error}
        />
      </div>
    </Section>
  );
};

const CacheSection = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <Section title={t('settings.cache')} description={t('settings.cacheHint')}>
      <div class="grid gap-4 sm:grid-cols-2">
        <SettingNumber
          settings={props.settings}
          error={props.error}
          name="cache_max_entry_bytes"
          unit="bytes"
          min={1}
        />
        <SettingNumber
          settings={props.settings}
          error={props.error}
          name="cache_max_entries"
          unit="entries"
          min={1}
        />
        <SettingNumber
          settings={props.settings}
          error={props.error}
          name="cache_max_total_bytes"
          unit="bytes"
          min={1}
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
    <div
      onInput={(event) => {
        if (event.target instanceof HTMLInputElement)
          setBytes(event.target.valueAsNumber);
      }}
    >
      <NumberField
        name="max_body_bytes"
        label={t('settings.max_body_bytes')}
        hint={t('settings.max_body_bytesHint', {
          size: formatBytes(Number.isFinite(bytes()) ? bytes() : props.value),
        })}
        unit={t('settings.unit.bytes')}
        value={props.value}
        min={64 * 1024}
        max={50 * mib}
        required
        error={fieldError(props.error, 'max_body_bytes')}
      />
    </div>
  );
};
