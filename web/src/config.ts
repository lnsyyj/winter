// Single source of truth for environment-tunable values.
// Vite injects VITE_* variables at build time; dev proxy handles /api locally.
export const config = {
  apiBase: import.meta.env.VITE_API_BASE ?? '/api/v1',
  appName: 'Winter Console',
} as const
