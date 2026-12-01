import solid from '@solidjs/vite-plugin';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

const backend = 'http://localhost:8080';

export default defineConfig({
  plugins: [solid(), tailwindcss()],
  server: {
    port: 5173,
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
  build: { outDir: 'dist', emptyOutDir: true },
});
