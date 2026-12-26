import tailwindcss from '@tailwindcss/vite'
import { devtools } from '@tanstack/devtools-vite'
import { tanstackStart } from '@tanstack/react-start/plugin/vite'
import viteReact from '@vitejs/plugin-react'
import { nitro } from 'nitro/vite'
import { configDefaults, defineConfig } from 'vitest/config'

export default defineConfig(({ command, mode }) => ({
  resolve: { tsconfigPaths: true },
  server: {
    watch: {
      // Bind mounts can drop inotify events, so Docker development polls.
      usePolling: process.env.VITE_USE_POLLING === 'true',
      interval: 300,
    },
  },
  plugins:
    mode === 'test'
      ? [viteReact()]
      : [
          devtools(),
          tailwindcss(),
          tanstackStart(),
          ...(command === 'build' ? [nitro()] : []),
          viteReact(),
        ],
  test: {
    environment: 'jsdom',
    exclude: [...configDefaults.exclude, 'e2e/**'],
  },
}))
