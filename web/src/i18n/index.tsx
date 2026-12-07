import {
  createContext,
  createEffect,
  createSignal,
  type ParentProps,
  useContext,
} from 'solid-js';
import { ApiError } from '../api/client';
import * as common from './messages/common';
import * as feeds from './messages/feeds';
import * as home from './messages/home';
import * as script from './messages/script';
import * as settings from './messages/settings';

const messages = {
  zh: {
    ...common.zh,
    ...settings.zh,
    ...home.zh,
    ...script.zh,
    ...feeds.zh,
  },
  en: {
    ...common.en,
    ...settings.en,
    ...home.en,
    ...script.en,
    ...feeds.en,
  },
};

const localeKey = 'moonfeed.locale';

export type Locale = keyof typeof messages;

export type MessageKey = keyof typeof messages.zh;

export type Translate = (
  key: MessageKey,
  params?: Record<string, string | number>
) => string;

type I18n = {
  t: Translate;
  locale: () => Locale;
  setLocale: (locale: Locale) => void;
  translateError: (error: unknown) => string;
};

const I18nContext = createContext<I18n>();

const readSavedLocale = () => {
  try {
    return localStorage.getItem(localeKey);
  } catch {
    return null;
  }
};

const initialLocale = (): Locale => {
  const saved = readSavedLocale();
  if (saved === 'zh' || saved === 'en') {
    return saved;
  }

  return navigator.language.toLowerCase().startsWith('zh') ? 'zh' : 'en';
};

const syncLocale = (locale: Locale) => {
  document.documentElement.lang = locale;
  try {
    localStorage.setItem(localeKey, locale);
  } catch {
    // Storage may be disabled even when the page can change language.
    return;
  }
};

const isMessageKey = (key: string): key is MessageKey =>
  Object.hasOwn(messages.zh, key);

const detailedErrorCodes = new Set(['validation', 'upstream', 'script']);

export const translateError = (error: unknown, t: Translate): string => {
  if (!(error instanceof ApiError)) {
    return t('errors.internal');
  }

  const key = `errors.${error.code}`;
  if (key === 'errors.detail' || !isMessageKey(key)) {
    return error.message;
  }

  const message = t(key);
  if (detailedErrorCodes.has(error.code) && error.message) {
    return t('errors.detail', { message, detail: error.message });
  }

  return message;
};

export const I18nProvider = (props: ParentProps) => {
  const [locale, setLocale] = createSignal(initialLocale(), { name: 'locale' });
  createEffect(locale, syncLocale, { name: 'document locale' });

  const t: Translate = (key, params) => {
    const language = locale();

    return messages[language][key].replace(
      /\{(\w+)\}/g,
      (placeholder, name: string) => {
        if (!params || !Object.hasOwn(params, name)) {
          return placeholder;
        }

        const value = params[name];

        return typeof value === 'number'
          ? value.toLocaleString(language)
          : value;
      }
    );
  };

  const value = {
    t,
    locale,
    setLocale,
    translateError: (error: unknown) => translateError(error, t),
  };

  return <I18nContext value={value}>{props.children}</I18nContext>;
};

export const useI18n = () => useContext(I18nContext);
