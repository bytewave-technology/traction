/** @type {import('tailwindcss').Config} */
export default {
  darkMode: ['class'],
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      fontFamily: {
        sans: ['"Instrument Sans Variable"', 'ui-sans-serif', 'system-ui', '-apple-system', '"Segoe UI"', 'sans-serif'],
        mono: ['"Geist Mono Variable"', 'ui-monospace', 'SFMono-Regular', 'Menlo', 'monospace'],
      },
      // Nothing in the product is set smaller than 2xs.
      fontSize: {
        '2xs': ['12px', '16px'],
        xs: ['13px', '18px'],
        sm: ['14px', '20px'],
        base: ['15px', '23px'],
        lg: ['17px', '24px'],
        xl: ['21px', '27px'],
        '2xl': ['26px', '32px'],
      },
      colors: {
        background: 'rgb(var(--bg-rgb) / <alpha-value>)',
        surface: 'rgb(var(--surface-rgb) / <alpha-value>)',
        'surface-elevated': 'rgb(var(--surface-elevated-rgb) / <alpha-value>)',
        sidebar: 'rgb(var(--sidebar-rgb) / <alpha-value>)',
        secondary: 'rgb(var(--secondary-rgb) / <alpha-value>)',
        border: 'var(--border)',
        'border-strong': 'var(--border-strong)',
        foreground: 'rgb(var(--fg-rgb) / <alpha-value>)',
        muted: 'rgb(var(--fg-muted-rgb) / <alpha-value>)',
        subtle: 'rgb(var(--fg-subtle-rgb) / <alpha-value>)',
        primary: {
          DEFAULT: 'rgb(var(--primary-rgb) / <alpha-value>)',
          dark: 'rgb(var(--primary-dark-rgb) / <alpha-value>)',
          foreground: '#FFFFFF',
        },
        // The brand blue as text: links and selected items.
        accent: 'rgb(var(--accent-rgb) / <alpha-value>)',
        positive: 'rgb(var(--positive-rgb) / <alpha-value>)',
        negative: 'rgb(var(--negative-rgb) / <alpha-value>)',
        warning: 'rgb(var(--warning-rgb) / <alpha-value>)',
      },
      opacity: { 12: '0.12' },
      borderRadius: { xl: '12px', lg: '8px', md: '7px', sm: '5px' },
      boxShadow: {
        card: 'none',
        pill: '0 1px 2px rgb(16 20 40 / 0.08)',
        'card-lg': '0 12px 32px -8px rgb(16 20 40 / 0.22), 0 2px 6px rgb(16 20 40 / 0.08)',
      },
      transitionDuration: { DEFAULT: '120ms' },
      keyframes: {
        'fade-in': { from: { opacity: '0' } },
        'sheet-in': { from: { transform: 'translateX(24px)', opacity: '0' } },
        'sheet-left': { from: { transform: 'translateX(-24px)', opacity: '0' } },
        'pop-in': { from: { transform: 'translateY(-4px)', opacity: '0' } },
      },
      animation: {
        'fade-in': 'fade-in 120ms ease-out',
        'sheet-in': 'sheet-in 180ms cubic-bezier(0.22, 1, 0.36, 1)',
        'sheet-left': 'sheet-left 180ms cubic-bezier(0.22, 1, 0.36, 1)',
        'pop-in': 'pop-in 120ms ease-out',
      },
    },
  },
  plugins: [],
};
