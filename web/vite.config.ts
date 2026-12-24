import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'
import manifest from './package.json' with { type: 'json' }

const backend = { target: process.env.MAGIRACK_BACKEND ?? 'http://127.0.0.1:8420', ws: true }

export default defineConfig({
  plugins: [react()],
  define: { 'import.meta.env.VERSION': JSON.stringify(manifest.version) },
  server: { host: true, proxy: { '/api': backend } },
  build: { chunkSizeWarningLimit: 2000 },
})
