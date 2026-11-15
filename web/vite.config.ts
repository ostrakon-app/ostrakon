import path from 'path';
import { defineConfig, loadEnv, searchForWorkspaceRoot } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

// Docs markdown is bundled from the repo docs/ folder (single source of truth).
// Overridable for the production image, where web/ is copied to /app.
const docsDir = process.env.BECOUNTED_DOCS_DIR ?? path.resolve(__dirname, '../docs');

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
            target: 'http://localhost:3000',
            changeOrigin: true,
          },
        },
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
      test: {
        globals: true,
        environment: 'jsdom',
        setupFiles: ['./src/test/setup.ts'],
        include: ['src/**/*.{test,spec}.{ts,tsx}'],
        css: false,
      },
    };
});
