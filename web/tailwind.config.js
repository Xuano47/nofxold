/** @type {import('tailwindcss').Config} */
export default {
  content: [
    "./index.html",
    "./src/**/*.{js,ts,jsx,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        'nofx-gold': {
          DEFAULT: '#111111',
          dim: 'rgba(17, 17, 17, 0.06)',
          glow: 'rgba(17, 17, 17, 0.12)',
          highlight: '#262626',
        },
        'nofx-bg': {
          DEFAULT: '#F7F7F5',
          deeper: '#ECECE8',
          lighter: '#FFFFFF',
        },
        'nofx-accent': '#111111',
        'nofx-text': {
          DEFAULT: '#111111',
          main: '#111111',
          muted: '#737373',
        },
        'nofx-success': '#15803D',
        'nofx-danger': '#B91C1C',
      },
      fontFamily: {
        sans: ['Inter', 'ui-sans-serif', 'system-ui', 'sans-serif'],
        mono: ['JetBrains Mono', 'IBM Plex Mono', 'Menlo', 'Monaco', 'Courier New', 'monospace'],
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(circle at center, var(--tw-gradient-stops))',
        'gradient-conic': 'conic-gradient(from 180deg at 50% 50%, var(--tw-gradient-stops))',
        'grid-pattern': "linear-gradient(to right, rgba(0,0,0,0.04) 1px, transparent 1px), linear-gradient(to bottom, rgba(0,0,0,0.04) 1px, transparent 1px)",
      },
      animation: {
        'pulse-slow': 'pulse 4s cubic-bezier(0.4, 0, 0.6, 1) infinite',
        'shimmer': 'shimmer 2s linear infinite',
      },
      keyframes: {
        shimmer: {
          '0%': { backgroundPosition: '-200% 0' },
          '100%': { backgroundPosition: '200% 0' },
        },
      },
      boxShadow: {
        'neon': '0 1px 3px 0 rgba(0, 0, 0, 0.08), 0 1px 2px 0 rgba(0, 0, 0, 0.04)',
        'neon-blue': '0 2px 4px 0 rgba(37, 99, 235, 0.15)',
      },
    },
  },
  plugins: [],
}
