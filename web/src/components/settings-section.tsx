import { type ParentProps, Show } from 'solid-js';
import type { Settings } from '../api/types';
import { useI18n } from '../i18n';
import type { SecretName } from './secret-field';
import { DeleteSecret } from './settings-footer';

export const groups = [
  'global',
  'fetch',
  'llm',
  'decision',
  'outputAuth',
] as const;

type Group = (typeof groups)[number];

const groupSecrets: Partial<Record<Group, SecretName>> = {
  fetch: 'browserless_token',
  llm: 'llm_api_key',
  decision: 'decision_api_key',
  outputAuth: 'rss_auth_password',
};

type GroupProps = ParentProps<{ group: Group; settings: Settings }>;

export const SettingsGroup = (props: GroupProps) => {
  const { t } = useI18n();
  const secret = () => {
    const name = groupSecrets[props.group];

    return name && props.settings[name] ? name : null;
  };

  return (
    <section
      id={`settings-${props.group}`}
      aria-labelledby={`settings-${props.group}-heading`}
      class="grid min-w-0 scroll-mt-6 gap-3"
    >
      <div class="grid gap-1">
        <h2
          id={`settings-${props.group}-heading`}
          tabindex="-1"
          class="text-lg font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          {t(`settings.${props.group}`)}
        </h2>
        <p class="text-sm text-base-content/70">
          {t(`settings.${props.group}Hint`)}
        </p>
      </div>
      <div class="@container min-w-0 divide-y divide-base-300 rounded-box border border-base-300 bg-base-100">
        {props.children}
        <Show when={secret()}>
          {(name) => (
            <div class="flex px-5 py-4 sm:px-6">
              <DeleteSecret name={name()} />
            </div>
          )}
        </Show>
      </div>
    </section>
  );
};

/** A row of a settings card. */
export const SettingsRow = (props: ParentProps) => (
  <div class="grid min-w-0 gap-5 px-5 py-5 sm:px-6">{props.children}</div>
);
