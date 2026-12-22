import path from 'path';
import { defineConfig, loadEnv, searchForWorkspaceRoot } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

// docs/api.md (API overview page) and docs/openapi.json (tests) come from the repo docs/ folder.
// Overridable for the production image, where web/ is copied to /app.
const docsDir = process.env.OSTRAKON_DOCS_DIR ?? path.resolve(__dirname, '../docs');

export default defineConfig(({ mode }) => {
    const env = loadEnv(mode, '.', '');
    return {
      server: {
        port: 5173,
        host: '0.0.0.0',
        // docs/ lives outside web/, so the dev server must be allowed to read it.
        fs: {
          allow: [searchForWorkspaceRoot(process.cwd()), docsDir],
        },
        proxy: {
          '/api': {
            target: process.env.OSTRAKON_DEV_API_PROXY ?? 'http://localhost:3000',
            changeOrigin: true,
          },
        },
      },
      // Build identity shown in Settings > About; set by CI through the VITE_APP_* env.
      define: {
        __APP_VERSION__: JSON.stringify(env.VITE_APP_VERSION || 'dev'),
        __APP_COMMIT__: JSON.stringify(env.VITE_APP_COMMIT || 'unknown'),
        __APP_BUILD_DATE__: JSON.stringify(env.VITE_APP_BUILD_DATE || 'unknown'),
      },
      plugins: [
        tailwindcss(),
        react(),
      ],
      resolve: {
        alias: {
          '@': path.resolve(__dirname, './src'),
          '@docs': docsDir,
        }
      },
      build: {
        rollupOptions: {
          output: {
            // Stable framework chunk: keeps the entry small and cacheable across deploys.
            manualChunks(id) {
              if (/node_modules\/(react|react-dom|react-router|react-router-dom|scheduler)\//.test(id)) {
                return 'react';
              }
            },
          },
        },
      },
      test: {
        globals: true,
        environment: 'jsdom',
        setupFiles: ['./src/test/setup.ts'],
        include: ['src/**/*.{test,spec}.{ts,tsx}'],
        css: false,
        // Tests that take 1-3 s alone pass 5 s on a loaded machine; 30 s still fails a hung one.
        testTimeout: 30_000,
      },
    };
});
