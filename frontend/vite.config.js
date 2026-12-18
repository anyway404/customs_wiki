import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      // The backend only accepts requests addressed to itself (see
      // requireOwnOrigin in backend/routes.go), so the dev proxy presents
      // them that way.
      '/api': {
        target: 'http://127.0.0.1:8090',
        changeOrigin: true,
        headers: { origin: 'http://127.0.0.1:8090' },
      },
    },
  },
})
