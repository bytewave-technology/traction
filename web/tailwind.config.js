/** @type {import('tailwindcss').Config} */
export default {
  darkMode: ['class'],
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      fontFamily: {
        sans: ['Inter', '-apple-system', 'BlinkMacSystemFont', 'Segoe UI', 'Roboto', 'sans-serif'],
        mono: ['JetBrains Mono', 'ui-monospace', 'SFMono-Regular', 'Menlo', 'monospace'],
      },
      colors: {
        background: 'rgb(var(--bg-rgb) / <alpha-value>)',
        surface: 'rgb(var(--surface-rgb) / <alpha-value>)',
        'surface-elevated': 'rgb(var(--surface-elevated-rgb) / <alpha-value>)',
        border: 'var(--border)',
        'border-strong': 'var(--border-strong)',
        foreground: 'rgb(var(--fg-rgb) / <alpha-value>)',
        muted: 'rgb(var(--fg-muted-rgb) / <alpha-value>)',
        subtle: 'rgb(var(--fg-subtle-rgb) / <alpha-value>)',
        primary: {
          DEFAULT: '#4A7BFF',
          dark: '#2443C4',
          foreground: '#FFFFFF',
        },
        positive: '#34D399',
        negative: '#F87171',
        warning: '#FBBF24',
      },
      borderRadius: {
        lg: '10px',
        md: '8px',
        sm: '6px',
      },
      transitionDuration: {
        DEFAULT: '150ms',
      },
    },
  },
  plugins: [],
};
