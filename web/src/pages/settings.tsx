import type { JSX } from '@solidjs/web';
import {
  createSignal,
  createUniqueId,
  For,
  flush,
  type ParentProps,
  Show,
} from 'solid-js';
import { ApiError, parseDailyTokenLimit, updateSettings } from '../api/client';
import type { Settings, SettingsUpdate } from '../api/types';
import { BrowserlessSection } from '../components/browserless-settings';
import { AsyncBoundary, ErrorAlert } from '../components/feedback';
import { fieldError, formError, TextField } from '../components/form-fields';
import { LLMSection } from '../components/llm-settings';
import { PageHeader } from '../components/page-header';
import { readSecret } from '../components/secret-field';
import { type SectionProps, SettingNumber } from '../components/setting-number';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { usePageSignal, useSettings } from '../resources';

const tabs = ['global', 'fetch', 'llm'] as const;

type Tab = (typeof tabs)[number];

type TabState = ReturnType<typeof useSettingsTabs>;

export const SettingsPage = () => {
  const { t } = useI18n();

  return (
    <section class="grid w-full max-w-4xl gap-6">
      <PageHeader title={t('settings.title')} />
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

const readSettings = (
  data: FormData,
  dailyTokenLimit: Settings['llm_daily_token_limit']
): SettingsUpdate => ({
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
  llm_daily_token_limit: dailyTokenLimit,
});

const useSettingsTabs = () => {
  const id = createUniqueId();
  const [selected, select] = createSignal<Tab>('global', {
    name: 'settings tab',
  });
  const panelId = (tab: Tab) => `${id}-${tab}-panel`;
  const tabId = (tab: Tab) => `${id}-${tab}-tab`;
  const reveal = (input: HTMLInputElement) => {
    const panel = input.closest('[role="tabpanel"]');
    const tab = tabs.find((candidate) => panel?.id === panelId(candidate));
    if (tab) select(tab);

    flush();
    input.focus();
  };

  return { selected, select, panelId, tabId, reveal };
};

const rejectedInput = (form: HTMLFormElement, error: unknown) => {
  if (!(error instanceof ApiError) || !error.field) return;

  const input = form.elements.namedItem(error.field);

  return input instanceof HTMLInputElement ? input : undefined;
};

const readValidSettings = (
  form: HTMLFormElement,
  validationMessage: string
) => {
  const limit = form.elements.namedItem('llm_daily_token_limit');
  if (!(limit instanceof HTMLInputElement)) return;

  const value = parseDailyTokenLimit(limit.value);
  limit.setCustomValidity(value === undefined ? validationMessage : '');
  const valid = form.checkValidity();

  return valid && value !== undefined
    ? readSettings(new FormData(form), value)
    : undefined;
};

const useSettingsSave = (tabState: TabState) => {
  const { t } = useI18n();
  const toast = useToast();
  const signal = usePageSignal();
  const [saved, setSaved] = createSignal<Settings | undefined>(undefined, {
    name: 'saved settings',
  });
  const [pending, setPending] = createSignal(false, {
    name: 'saving settings',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'settings error',
  });
  const save = async (form: HTMLFormElement, data: SettingsUpdate) => {
    setPending(true);
    setError(null);
    try {
      const values = await updateSettings(data, signal);
      if (signal.aborted) return;

      setSaved(values);
      setPending(false);
      toast.show(() => t('settings.saved'));
    } catch (failure) {
      if (signal.aborted) return;

      setError(failure);
      setPending(false);
      const input = rejectedInput(form, failure);
      if (input) tabState.reveal(input);
    }
  };
  const submit: JSX.EventHandler<HTMLFormElement, SubmitEvent> = (event) => {
    event.preventDefault();
    if (pending()) return;

    const form = event.currentTarget;
    const settings = readValidSettings(form, t('errors.validation'));
    if (settings) {
      void save(form, settings);
      return;
    }

    const invalid = form.querySelector<HTMLInputElement>('input:invalid');
    if (!invalid) return;

    tabState.reveal(invalid);
    invalid.reportValidity();
  };

  return { saved, pending, error, submit, clearError: () => setError(null) };
};

const SettingsForm = (props: { initial: Settings }) => {
  const tabState = useSettingsTabs();
  const save = useSettingsSave(tabState);
  let form: HTMLFormElement | undefined;

  return (
    <form
      ref={form}
      class="grid min-w-0 overflow-hidden rounded-box border border-base-300 bg-base-100"
      novalidate
      onSubmit={save.submit}
      onInput={save.clearError}
    >
      <SettingsTabs {...tabState} />
      <fieldset
        class="min-w-0"
        disabled={save.pending()}
        aria-busy={save.pending() ? 'true' : 'false'}
      >
        <Show when={save.saved() ?? props.initial} keyed>
          {(values) => (
            <SettingsPanels
              {...tabState}
              settings={values}
              error={save.error()}
            />
          )}
        </Show>
      </fieldset>
      <footer class="grid gap-3 border-t border-base-300 bg-base-200/50 px-5 py-4 sm:px-6">
        <Show when={formError(save.error(), form)}>
          {(error) => <ErrorAlert error={error()} />}
        </Show>
        <SaveButton pending={save.pending()} />
      </footer>
    </form>
  );
};

const SettingsTabs = (props: TabState) => {
  const { t } = useI18n();
  const moveFocus = (event: KeyboardEvent, tab: Tab) => {
    const index = tabs.indexOf(tab);
    const next = {
      ArrowLeft: tabs[(index + tabs.length - 1) % tabs.length],
      ArrowRight: tabs[(index + 1) % tabs.length],
      Home: tabs[0],
      End: tabs[tabs.length - 1],
    }[event.key];
    if (!next) return;

    event.preventDefault();
    props.select(next);
    document.getElementById(props.tabId(next))?.focus();
  };

  return (
    <div
      class="tabs tabs-border border-b border-base-300 px-2 sm:px-4"
      role="tablist"
      aria-label={t('settings.title')}
    >
      <For each={tabs}>
        {(tab) => (
          <button
            class={[
              'tab px-3 sm:px-5',
              { 'tab-active': props.selected() === tab },
            ]}
            type="button"
            role="tab"
            id={props.tabId(tab)}
            aria-controls={props.panelId(tab)}
            aria-selected={props.selected() === tab ? 'true' : 'false'}
            tabindex={props.selected() === tab ? 0 : -1}
            onClick={() => props.select(tab)}
            onKeyDown={(event) => moveFocus(event, tab)}
          >
            {t(`settings.${tab}`)}
          </button>
        )}
      </For>
    </div>
  );
};

const SettingsPanel = (props: ParentProps<TabState & { tab: Tab }>) => (
  <section
    class="@container p-5 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary sm:p-6"
    role="tabpanel"
    id={props.panelId(props.tab)}
    aria-labelledby={props.tabId(props.tab)}
    tabindex={0}
    hidden={props.selected() !== props.tab}
  >
    {props.children}
  </section>
);

const SettingsPanels = (props: TabState & SectionProps) => (
  <>
    <SettingsPanel {...props} tab="global">
      <SchedulingSettings settings={props.settings} error={props.error} />
    </SettingsPanel>
    <SettingsPanel {...props} tab="fetch">
      <FetchingSettings settings={props.settings} error={props.error} />
    </SettingsPanel>
    <SettingsPanel {...props} tab="llm">
      <LLMSection settings={props.settings} error={props.error} />
    </SettingsPanel>
  </>
);

const SaveButton = (props: { pending: boolean }) => {
  const { t } = useI18n();

  return (
    <div class="flex justify-end">
      <button class="btn btn-primary" type="submit" disabled={props.pending}>
        <span class="grid">
          <span
            class={['col-start-1 row-start-1', { invisible: props.pending }]}
            aria-hidden={props.pending ? 'true' : undefined}
          >
            {t('settings.save')}
          </span>
          <span
            class={[
              'col-start-1 row-start-1 flex items-center gap-2',
              { invisible: !props.pending },
            ]}
            aria-hidden={props.pending ? undefined : 'true'}
          >
            <span
              class="loading loading-spinner loading-xs"
              aria-hidden="true"
            />
            {t('settings.saving')}
          </span>
        </span>
      </button>
    </div>
  );
};

const SchedulingSettings = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <div class="grid gap-5">
      <p class="text-sm text-base-content/70">{t('settings.globalHint')}</p>
      <div class="grid gap-5 @lg:grid-cols-2">
        <SettingNumber
          {...props}
          name="concurrency"
          unit="workers"
          min={1}
          max={8}
        />
        <SettingNumber
          {...props}
          name="default_interval_min"
          unit="minutes"
          min={15}
          max={525600}
        />
        <SettingNumber
          {...props}
          name="default_max_items"
          unit="items"
          min={1}
          max={500}
        />
        <SettingNumber
          {...props}
          name="default_timeout_sec"
          unit="seconds"
          min={30}
          max={3600}
        />
        <SettingNumber
          {...props}
          name="default_memory_mib"
          unit="mib"
          min={16}
          max={1024}
        />
        <SettingNumber
          {...props}
          name="default_cache_mib"
          unit="mib"
          min={1}
          max={1024}
        />
      </div>
    </div>
  );
};

const FetchingSettings = (props: SectionProps) => {
  const { t } = useI18n();

  return (
    <div class="grid gap-5">
      <p class="text-sm text-base-content/70">{t('settings.fetchHint')}</p>
      <TextField
        name="user_agent"
        label={t('settings.user_agent')}
        value={props.settings.user_agent}
        required
        pattern={'.*\\S.*'}
        error={fieldError(props.error, 'user_agent')}
      />
      <BrowserlessSection {...props} />
    </div>
  );
};
