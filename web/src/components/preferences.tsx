import { For } from 'solid-js';
import { type Locale, useI18n } from '../i18n';
import { type ThemePreference, themes, useTheme } from '../theme';
import { Icon, type IconName } from './icons';

const languages: ReadonlyArray<{ value: Locale; label: string }> = [
  { value: 'zh', label: '简体中文' },
  { value: 'en', label: 'English' },
];

export const LanguageSelect = (props: { class?: string }) => {
  const { locale, setLocale, t } = useI18n();

  return (
    <label class={['select select-sm', props.class]}>
      <Icon name="globe" class="size-4 opacity-70" />
      <span class="sr-only">{t('prefs.language')}</span>
      <select
        value={locale()}
        onChange={(event) => {
          const next = event.currentTarget.value;
          if (next === 'zh' || next === 'en') setLocale(next);
        }}
      >
        <For each={languages}>
          {(language) => (
            <option value={language.value} lang={language.value}>
              {language.label}
            </option>
          )}
        </For>
      </select>
    </label>
  );
};

const themeIcons: Record<ThemePreference, IconName> = {
  system: 'monitor',
  light: 'sun',
  dark: 'moon',
};

export const ThemeSwitch = () => {
  const { t } = useI18n();
  const { theme, setTheme } = useTheme();

  return (
    <fieldset class="join">
      <legend class="sr-only">{t('prefs.theme')}</legend>
      <For each={themes}>
        {(option) => (
          <button
            type="button"
            class={[
              'btn join-item btn-sm btn-square',
              theme() === option ? 'btn-active' : 'btn-ghost',
            ]}
            title={t(`prefs.theme.${option}`)}
            aria-label={t(`prefs.theme.${option}`)}
            aria-pressed={theme() === option ? 'true' : 'false'}
            onClick={() => setTheme(option)}
          >
            <Icon name={themeIcons[option]} />
          </button>
        )}
      </For>
    </fieldset>
  );
};
