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
      class="grid min-w-0 scroll-mt-20 gap-5 border-t border-base-300 py-10 first:border-t-0 first:pt-0"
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
      <div class="@container grid min-w-0 gap-5">
        {props.children}
        <Show when={secret()}>
          {(name) => (
            <div class="flex">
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
  <div class="grid min-w-0 gap-5">{props.children}</div>
);
