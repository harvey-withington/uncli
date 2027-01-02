import { resolve } from 'node:path'
import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import { packageAliases } from './vite.aliases'

// The Android app's pages (decision 0063), built into its assets; the
// phone app's icons are its too.
export default defineConfig({
  root: resolve(__dirname, 'a'),
  base: './',
  publicDir: resolve(__dirname, 'm/public'),
  plugins: [svelte()],
  resolve: { alias: packageAliases },
  server: { fs: { allow: [resolve(__dirname)] } },
  build: {
    outDir: resolve(__dirname, '../../android/app/src/main/assets/www'),
    emptyOutDir: true,
    chunkSizeWarningLimit: 1500,
  },
})
