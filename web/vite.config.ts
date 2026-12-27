import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'path';

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://localhost:8080',
      '/ingest': 'http://localhost:8080',
      '/sdk.js': 'http://localhost:8080',
      '/sdk/': 'http://localhost:8080',
      '/healthz': 'http://localhost:8080',
      '/mcp': 'http://localhost:8080',
      '/oauth': 'http://localhost:8080',
      '/.well-known': 'http://localhost:8080',
      '/demo': 'http://localhost:8080',
    },
  },
  build: {
    outDir: '../internal/webembed/dist',
    emptyOutDir: true,
    sourcemap: false,
  },
});
