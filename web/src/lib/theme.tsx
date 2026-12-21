import React, { createContext, useContext, useEffect, useState } from 'react';

export type ThemeChoice = 'system' | 'light' | 'dark';

interface ThemeContextValue {
  /** What the person picked; "system" follows the device. */
  choice: ThemeChoice;
  theme: 'light' | 'dark';
  setTheme: (t: ThemeChoice) => void;
  toggleTheme: () => void;
}

const ThemeContext = createContext<ThemeContextValue>({
  choice: 'system',
  theme: 'light',
  setTheme: () => {},
  toggleTheme: () => {},
});

const KEY = 'traction_theme';
const darkQuery = '(prefers-color-scheme: dark)';

// index.html runs the same rule before the first paint: keep them equal.
export function ThemeProvider({ children }: { children: React.ReactNode }) {
  const [choice, setChoice] = useState<ThemeChoice>(() => {
    const saved = localStorage.getItem(KEY);
    return saved === 'light' || saved === 'dark' ? saved : 'system';
  });
  const [systemDark, setSystemDark] = useState(() => window.matchMedia(darkQuery).matches);
  const theme = choice === 'system' ? (systemDark ? 'dark' : 'light') : choice;

  useEffect(() => {
    const mq = window.matchMedia(darkQuery);
    const onChange = () => setSystemDark(mq.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  useEffect(() => {
    document.documentElement.classList.toggle('dark', theme === 'dark');
    if (choice === 'system') localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, choice);
  }, [theme, choice]);

  return (
    <ThemeContext.Provider
      value={{ choice, theme, setTheme: setChoice, toggleTheme: () => setChoice(theme === 'dark' ? 'light' : 'dark') }}
    >
      {children}
    </ThemeContext.Provider>
  );
}

export function useTheme() {
  return useContext(ThemeContext);
}
