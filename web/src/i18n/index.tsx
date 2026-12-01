import {
  createContext,
  createEffect,
  createSignal,
  type ParentProps,
  useContext,
} from 'solid-js';
import { ApiError } from '../api';
import * as common from './messages/common';
import * as feeds from './messages/feeds';
import * as script from './messages/script';
import * as settings from './messages/settings';

const messages = {
  zh: { ...common.zh, ...settings.zh, ...feeds.zh, ...script.zh },
  en: { ...common.en, ...settings.en, ...feeds.en, ...script.en },
};

const localeKey = 'moonfeed.locale';

export type Locale = keyof typeof messages;

export type MessageKey = keyof typeof messages.zh;

type Translate = (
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

const initialLocale = (): Locale => {
  try {
    const saved = localStorage.getItem(localeKey);
    if (saved === 'zh' || saved === 'en') {
      return saved;
    }
  } catch {
    return navigator.language.toLowerCase().startsWith('zh') ? 'zh' : 'en';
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

export const translateError = (error: unknown, t: Translate): string => {
  if (!(error instanceof ApiError)) {
    return t('errors.internal');
  }

  const key = `errors.${error.code}`;
  if (!isMessageKey(key)) {
    return error.message;
  }

  const message = t(key);
  if (
    error.code === 'validation' ||
    error.code === 'upstream' ||
    error.code === 'script'
  ) {
    return t('errors.detail', { message, detail: error.message });
  }

  return message;
};

export const I18nProvider = (props: ParentProps) => {
  const [locale, setLocale] = createSignal(initialLocale(), { name: 'locale' });
  createEffect(locale, syncLocale, { name: 'document locale' });

  const t: Translate = (key, params) =>
    messages[locale()][key].replace(
      /\{(\w+)\}/g,
      (placeholder, name: string) =>
        params && Object.hasOwn(params, name)
          ? String(params[name])
          : placeholder
    );

  const value = {
    t,
    locale,
    setLocale,
    translateError: (error: unknown) => translateError(error, t),
  };

  return <I18nContext value={value}>{props.children}</I18nContext>;
};

export const useI18n = () => useContext(I18nContext);
