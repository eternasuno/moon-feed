import type { JSX } from '@solidjs/web';
import {
  createSignal,
  createUniqueId,
  flush,
  type ParentProps,
  Show,
} from 'solid-js';
import { updateSettings } from '../api/client';
import type { Settings, SettingsUpdate } from '../api/types';
import { BrowserlessSection } from '../components/browserless-settings';
import { DecisionSection } from '../components/decision-settings';
import { AsyncBoundary } from '../components/feedback';
import { formError } from '../components/form-fields';
import { LLMSection } from '../components/llm-settings';
import { OutputAuthSection } from '../components/output-auth-settings';
import { PageHeader } from '../components/page-header';
import { type SectionProps, SettingNumber } from '../components/setting-number';
import { SettingText } from '../components/setting-text';
import { SaveFooter, tabSecrets } from '../components/settings-footer';
import { SettingsRow, SettingsSection } from '../components/settings-section';
import { TabList } from '../components/tab-list';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { usePageSignal, useSettings } from '../resources';
import {
  readValidSettings,
  rejectedInput,
  requiredServices,
} from './settings-data';

const tabs = ['global', 'fetch', 'llm', 'decision', 'outputAuth'] as const;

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

const reportInvalidSetting = (form: HTMLFormElement, tabState: TabState) => {
  const invalid = form.querySelector<HTMLInputElement>('input:invalid');
  if (!invalid) return;

  tabState.reveal(invalid);
  invalid.reportValidity();
};

const useSettingsSave = (
  tabState: TabState,
  initial: () => Settings,
  onSaved: () => void
) => {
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
      onSaved();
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
    const settings = readValidSettings(
      form,
      t('errors.validation'),
      requiredServices(saved() ?? initial(), {
        llm: t('settings.llmRequired'),
        decision: t('settings.decisionRequired'),
      }),
      event.submitter
    );
    if (settings) return void save(form, settings);

    reportInvalidSetting(form, tabState);
  };

  return { saved, pending, error, submit, clearError: () => setError(null) };
};

const SettingsForm = (props: { initial: Settings }) => {
  const tabState = useSettingsTabs();
  const [dirty, setDirty] = createSignal(false, { name: 'settings changed' });
  const save = useSettingsSave(
    tabState,
    () => props.initial,
    () => setDirty(false)
  );
  let form: HTMLFormElement | undefined;
  const footer = (tab: Tab) => (
    <SaveFooter
      error={formError(save.error(), form)}
      pending={save.pending()}
      secret={tabSecrets[tab]}
      settings={save.saved() ?? props.initial}
    />
  );

  return (
    <form
      ref={form}
      class="grid min-w-0 gap-6"
      novalidate
      onSubmit={save.submit}
      onInput={() => {
        save.clearError();
        setDirty(true);
      }}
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
              dirty={dirty()}
              footer={footer}
            />
          )}
        </Show>
      </fieldset>
    </form>
  );
};

const SettingsTabs = (props: TabState) => {
  const { t } = useI18n();

  return (
    <TabList
      tabs={tabs}
      label={t('settings.title')}
      labelOf={(tab) => t(`settings.${tab}`)}
      selected={props.selected()}
      onSelect={props.select}
      tabId={props.tabId}
      panelId={props.panelId}
    />
  );
};

type PanelsProps = TabState &
  SectionProps & { dirty: boolean; footer: (tab: Tab) => JSX.Element };

const Panel = (props: ParentProps<PanelsProps & { tab: Tab }>) => {
  const { t } = useI18n();

  return (
    <SettingsSection
      id={props.panelId(props.tab)}
      labelledBy={props.tabId(props.tab)}
      hint={t(`settings.${props.tab}Hint`)}
      active={props.selected() === props.tab}
      dirty={props.dirty}
      footer={() => props.footer(props.tab)}
    >
      {props.children}
    </SettingsSection>
  );
};

const SettingsPanels = (props: PanelsProps) => (
  <>
    <Panel {...props} tab="global">
      <SchedulingSettings settings={props.settings} error={props.error} />
    </Panel>
    <Panel {...props} tab="fetch">
      <SettingsRow>
        <SettingText
          name="user_agent"
          settings={props.settings}
          error={props.error}
          required
          pattern={'.*\\S.*'}
        />
      </SettingsRow>
      <BrowserlessSection settings={props.settings} error={props.error} />
    </Panel>
    <Panel {...props} tab="llm">
      <LLMSection settings={props.settings} error={props.error} />
    </Panel>
    <Panel {...props} tab="decision">
      <DecisionSection settings={props.settings} error={props.error} />
    </Panel>
    <Panel {...props} tab="outputAuth">
      <OutputAuthSection settings={props.settings} error={props.error} />
    </Panel>
  </>
);

const SchedulingSettings = (props: SectionProps) => (
  <SettingsRow>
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
  </SettingsRow>
);
