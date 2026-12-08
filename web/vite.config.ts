import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Dev proxy: nginx strips /api in production; in dev we do the same here so
// the browser only ever talks to same-origin /api.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8081',
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/api/, ''),
      },
    },
  },
})
