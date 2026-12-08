import {
  createContext,
  createEffect,
  createSignal,
  type ParentProps,
  useContext,
} from 'solid-js';

export const themes = ['system', 'light', 'dark'] as const;

export type ThemePreference = (typeof themes)[number];

type Theme = {
  theme: () => ThemePreference;
  setTheme: (theme: ThemePreference) => void;
};

const ThemeContext = createContext<Theme>();

const themeKey = 'moonfeed.theme';

/** The daisyUI theme each explicit preference selects. */
const themeNames = { light: 'winter', dark: 'night' } as const;

const initialTheme = (): ThemePreference => {
  try {
    const saved = localStorage.getItem(themeKey);

    return saved === 'light' || saved === 'dark' ? saved : 'system';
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
    return;
  }
};

export const ThemeProvider = (props: ParentProps) => {
  const [theme, setTheme] = createSignal(initialTheme(), { name: 'theme' });
  createEffect(theme, applyTheme, { name: 'document theme' });

  return (
    <ThemeContext value={{ theme, setTheme }}>{props.children}</ThemeContext>
  );
};

export const useTheme = () => useContext(ThemeContext);
