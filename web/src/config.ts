// Single source of truth for build-time tunable values.
//
// Purpose: every module reads environment-derived settings from here instead
// of touching import.meta.env directly, so defaults and fallbacks live in one place.
//
// Fields:
//   - apiBase: base path for all API calls. Injected by Vite at BUILD time via
//     VITE_API_BASE; falls back to '/api/v1' (Nginx strips the /api prefix and
//     reverse-proxies to the Go server). Changing this requires a rebuild.
//   - appName: display name shown in the page title and header.
//
// Side effects: none. This is a frozen (`as const`) read-only object.
// Note: VITE_* variables are baked into the bundle and are NOT secrets — never
// put credentials here.
export const config = {
  apiBase: import.meta.env.VITE_API_BASE ?? '/api/v1',
  appName: 'Winter Console',
} as const
