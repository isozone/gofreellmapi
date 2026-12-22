import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// Dev proxy to the Go gateway so the SPA talks to :8080 without CORS.
export default defineConfig({
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: { '/v1': 'http://127.0.0.1:8080', '/healthz': 'http://127.0.0.1:8080', '/api': 'http://127.0.0.1:8080' },
  },
})
