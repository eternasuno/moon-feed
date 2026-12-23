import type { JSX } from '@solidjs/web';
import { createSignal, For, flush, onSettled, Show } from 'solid-js';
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
import { SaveBar } from '../components/settings-footer';
import {
  groups,
  SettingsGroup,
  SettingsRow,
} from '../components/settings-section';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { usePageSignal, useSettings } from '../resources';
import {
  readValidSettings,
  rejectedInput,
  requiredServices,
} from './settings-data';

export const SettingsPage = () => {
  const { t } = useI18n();

  return (
    <section class="grid w-full max-w-6xl gap-6">
      <PageHeader title={t('settings.title')} />
      <AsyncBoundary>
        <div class="grid min-w-0 gap-8 lg:grid-cols-[11rem_minmax(0,1fr)] lg:gap-10">
          <SettingsToc />
          <LoadedSettings />
        </div>
      </AsyncBoundary>
    </section>
  );
};

const LoadedSettings = () => {
  const settings = useSettings();

  return <SettingsForm initial={settings()} />;
};

const reveal = (input: HTMLInputElement) => {
  flush();
  input.scrollIntoView({ block: 'center' });
  input.focus({ preventScroll: true });
};

const reportInvalidSetting = (form: HTMLFormElement) => {
  const invalid = form.querySelector<HTMLInputElement>('input:invalid');
  if (!invalid) return;

  reveal(invalid);
  invalid.reportValidity();
};

const useSettingsSave = (initial: () => Settings, onSaved: () => void) => {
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
      if (input) reveal(input);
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

    reportInvalidSetting(form);
  };

  return { saved, pending, error, submit, clearError: () => setError(null) };
};

const SettingsForm = (props: { initial: Settings }) => {
  const [dirty, setDirty] = createSignal(false, { name: 'settings changed' });
  const save = useSettingsSave(
    () => props.initial,
    () => setDirty(false)
  );
  let form: HTMLFormElement | undefined;
  let saveButton: HTMLButtonElement | undefined;

  return (
    <form
      ref={form}
      class="grid min-w-0 gap-8"
      novalidate
      onSubmit={save.submit}
      onInput={() => {
        save.clearError();
        setDirty(true);
      }}
      onKeyDown={(event) => {
        if (event.key !== 'Enter' || event.isComposing) return;
        if (!(event.target instanceof HTMLInputElement)) return;

        event.preventDefault();
        event.currentTarget.requestSubmit(saveButton);
      }}
    >
      <fieldset
        class="grid min-w-0"
        disabled={save.pending()}
        aria-busy={save.pending() ? 'true' : 'false'}
      >
        <Show when={save.saved() ?? props.initial} keyed>
          {(values) => (
            <SettingsGroups settings={values} error={save.error()} />
          )}
        </Show>
        <SaveBar
          dirty={dirty()}
          error={formError(save.error(), form)}
          pending={save.pending()}
          buttonRef={(button) => {
            saveButton = button;
          }}
        />
      </fieldset>
    </form>
  );
};

type Group = (typeof groups)[number];

const sectionInView = (): Group => {
  const page = document.documentElement;
  if (window.scrollY + window.innerHeight >= page.scrollHeight - 2) {
    return groups[groups.length - 1];
  }

  const line = window.innerHeight * 0.4;
  const passed = groups.filter((group) => {
    const section = document.getElementById(`settings-${group}`);

    return section && section.getBoundingClientRect().top <= line;
  });

  return passed.at(-1) ?? groups[0];
};

const trackSections = (select: (group: Group) => void) => {
  const update = () => select(sectionInView());
  window.addEventListener('scroll', update, { passive: true });

  return () => window.removeEventListener('scroll', update);
};

const SettingsToc = () => {
  const { t } = useI18n();
  const [current, setCurrent] = createSignal<Group>('global');
  onSettled(() => trackSections(setCurrent));

  const navigate = (group: Group) => {
    setCurrent(group);
    const id = `settings-${group}`;
    const reduced = matchMedia('(prefers-reduced-motion: reduce)');
    document.getElementById(id)?.scrollIntoView({
      block: 'start',
      behavior: reduced.matches ? 'auto' : 'smooth',
    });
    document.getElementById(`${id}-heading`)?.focus({ preventScroll: true });
  };

  return (
    <nav aria-label={t('settings.sections')} class="hidden lg:block">
      <div class="sticky top-24 grid gap-2">
        <p class="px-3 text-xs font-semibold text-base-content/70">
          {t('settings.sections')}
        </p>
        <ul>
          <For each={groups}>
            {(group) => (
              <li>
                <button
                  type="button"
                  class={[
                    'w-full border-s-2 px-3 py-2 text-start text-sm',
                    current() === group
                      ? 'border-primary font-medium text-primary'
                      : 'border-transparent text-base-content/70 hover:text-base-content',
                  ]}
                  aria-current={current() === group ? 'true' : undefined}
                  onClick={() => navigate(group)}
                >
                  {t(`settings.${group}`)}
                </button>
              </li>
            )}
          </For>
        </ul>
      </div>
    </nav>
  );
};

const SettingsGroups = (props: SectionProps) => (
  <>
    <SettingsGroup settings={props.settings} group="global">
      <SchedulingSettings settings={props.settings} error={props.error} />
    </SettingsGroup>
    <SettingsGroup settings={props.settings} group="fetch">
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
    </SettingsGroup>
    <SettingsGroup settings={props.settings} group="llm">
      <LLMSection settings={props.settings} error={props.error} />
    </SettingsGroup>
    <SettingsGroup settings={props.settings} group="decision">
      <DecisionSection settings={props.settings} error={props.error} />
    </SettingsGroup>
    <SettingsGroup settings={props.settings} group="outputAuth">
      <OutputAuthSection settings={props.settings} error={props.error} />
    </SettingsGroup>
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
