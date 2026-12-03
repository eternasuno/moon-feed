import type { JSX } from '@solidjs/web';
import { createSignal, onCleanup, Show } from 'solid-js';
import { updateSettings } from '../api/client';
import type { Settings, SettingsUpdate } from '../api/types';
import { BrowserlessSection } from '../components/browserless-settings';
import { AsyncBoundary, ErrorAlert } from '../components/feedback';
import { fieldError, formError, TextField } from '../components/form-fields';
import { Icon } from '../components/icons';
import { LLMSection } from '../components/llm-settings';
import { PageHeader, Section } from '../components/page-header';
import { readSecret } from '../components/secret-field';
import { type SectionProps, SettingNumber } from '../components/setting-number';
import { useToast } from '../components/toast';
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

const readSettings = (data: FormData): SettingsUpdate => ({
  concurrency: Number(data.get('concurrency')),
  default_interval_min: Number(data.get('default_interval_min')),
  default_max_items: Number(data.get('default_max_items')),
  default_timeout_sec: Number(data.get('default_timeout_sec')),
  default_memory_mib: Number(data.get('default_memory_mib')),
  default_cache_mib: Number(data.get('default_cache_mib')),
  user_agent: String(data.get('user_agent')),
  browserless_endpoint: String(data.get('browserless_endpoint')).trim(),
  browserless_token: readSecret(data, 'browserless_token'),
  llm_base_url: String(data.get('llm_base_url')).trim(),
  llm_api_key: readSecret(data, 'llm_api_key'),
  llm_model: String(data.get('llm_model')).trim(),
  llm_timeout_sec: Number(data.get('llm_timeout_sec')),
  llm_daily_token_limit: Number(data.get('llm_daily_token_limit')),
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
              <BrowserlessSection settings={values} error={form.error()} />
              <LLMSection settings={values} error={form.error()} />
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
          name="default_interval_min"
          unit="minutes"
          min={15}
          max={525600}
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
      name="default_timeout_sec"
      unit="seconds"
      min={30}
      max={3600}
    />
    <SettingNumber
      settings={props.settings}
      error={props.error}
      name="default_memory_mib"
      unit="mib"
      min={16}
      max={1024}
    />
    <SettingNumber
      settings={props.settings}
      error={props.error}
      name="default_cache_mib"
      unit="mib"
      min={1}
      max={1024}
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
    </Section>
  );
};
