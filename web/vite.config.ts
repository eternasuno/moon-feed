import solid from '@solidjs/vite-plugin';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vitest/config';

const backend = 'http://localhost:8080';

export default defineConfig({
  plugins: [solid(), tailwindcss()],
  server: {
    strictPort: true,
    proxy: {
      '/api': backend,
      '/feeds': {
        target: backend,
        bypass: (request) => {
          const path = request.url?.split('?')[0];
          if (!path?.endsWith('.xml')) {
            return '/index.html';
          }
        },
      },
    },
  },
  test: {
    environment: 'happy-dom',
    include: ['test/**/*.test.{ts,tsx}'],
    setupFiles: ['test/setup.ts'],
    restoreMocks: true,
    unstubGlobals: true,
  },
});
