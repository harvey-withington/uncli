import { defineConfig } from 'vitest/config'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import { packageAliases } from './vite.aliases'

export default defineConfig({
  plugins: [svelte({ hot: false })],
  // Use Svelte's browser build in jsdom, or mount() picks the SSR entry.
  resolve: { conditions: ['browser'], alias: packageAliases },
  // Tests read the UI contract (docs/UI-CONVENTIONS.md) to check it against the code.
  server: { fs: { allow: ['.', '../../docs'] } },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.ts', 'packages/*/src/**/*.test.ts'],
    setupFiles: ['src/test-setup.ts'],
  },
})
