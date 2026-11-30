import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Served at the site root by portholed (embedded from web/dist).
export default defineConfig({
  base: '/',
  plugins: [react()],
  server: { proxy: { '/api': 'http://127.0.0.1:2080' } },
  build: { outDir: 'dist', emptyOutDir: true },
})
