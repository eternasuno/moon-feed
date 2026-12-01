import {
  createContext,
  createEffect,
  createSignal,
  type ParentProps,
  useContext,
} from 'solid-js';

export const themes = ['system', 'light', 'dark'] as const;

export type ThemePreference = (typeof themes)[number];

const themeKey = 'moonfeed.theme';

const themeNames = { light: 'moonlight', dark: 'midnight' } as const;

const isTheme = (value: unknown): value is ThemePreference =>
  themes.some((theme) => theme === value);

const initialTheme = (): ThemePreference => {
  try {
    const saved = localStorage.getItem(themeKey);

    return isTheme(saved) ? saved : 'system';
  } catch {
    return 'system';
  }
};

const applyTheme = (theme: ThemePreference) => {
  const root = document.documentElement;
  if (theme === 'system') {
    root.removeAttribute('data-theme');
  } else {
    root.dataset.theme = themeNames[theme];
  }

  try {
    localStorage.setItem(themeKey, theme);
  } catch {
    // The theme still applies to this page when storage is unavailable.
    return;
  }
};

type Theme = {
  theme: () => ThemePreference;
  setTheme: (theme: ThemePreference) => void;
};

const ThemeContext = createContext<Theme>();

export const ThemeProvider = (props: ParentProps) => {
  const [theme, setTheme] = createSignal(initialTheme(), { name: 'theme' });
  createEffect(theme, applyTheme, { name: 'document theme' });

  return (
    <ThemeContext value={{ theme, setTheme }}>{props.children}</ThemeContext>
  );
};

export const useTheme = () => useContext(ThemeContext);
