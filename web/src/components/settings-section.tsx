import type { JSX } from '@solidjs/web';
import { type ParentProps, Show } from 'solid-js';
import { useI18n } from '../i18n';

const SaveState = (props: { dirty: boolean }) => {
  const { t } = useI18n();

  return (
    <span
      class={[
        'badge badge-soft gap-1.5',
        props.dirty ? 'badge-warning' : 'badge-success',
      ]}
    >
      <span class="size-1.5 rounded-full bg-current" aria-hidden="true" />
      {t(props.dirty ? 'settings.unsaved' : 'settings.upToDate')}
    </span>
  );
};

type SectionProps = ParentProps<{
  id: string;
  labelledBy: string;
  hint: string;
  active: boolean;
  dirty: boolean;
  /** Rendered at the bottom of the card while the section is shown. */
  footer: () => JSX.Element;
}>;

/**
 * One settings tab panel: a card that opens with the section hint and save
 * state, then rows separated by rules, ending in the save actions.
 */
export const SettingsSection = (props: SectionProps) => (
  <section
    class="@container min-w-0 divide-y divide-base-300 rounded-box border border-base-300 bg-base-100 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary"
    role="tabpanel"
    id={props.id}
    aria-labelledby={props.labelledBy}
    // biome-ignore lint/a11y/noNoninteractiveTabindex: tabpanel per WAI-ARIA tabs pattern
    tabindex={0}
    hidden={!props.active}
  >
    <header class="flex flex-wrap items-start justify-between gap-x-4 gap-y-2 px-5 py-4 sm:px-6">
      <p class="min-w-0 flex-1 basis-64 text-sm text-base-content/70">
        {props.hint}
      </p>
      <SaveState dirty={props.dirty} />
    </header>
    {props.children}
    <Show when={props.active}>
      <footer class="grid gap-3 px-5 py-4 sm:px-6">{props.footer()}</footer>
    </Show>
  </section>
);

/** A row of a settings card. */
export const SettingsRow = (props: ParentProps) => (
  <div class="grid min-w-0 gap-5 px-5 py-5 sm:px-6">{props.children}</div>
);
