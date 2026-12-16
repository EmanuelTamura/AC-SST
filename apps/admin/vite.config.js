import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// La aplicación web se sirve en /admin/ desde el backend Go (mismo origen que la API).
// En desarrollo, Vite reenvía /api al backend local.
export default defineConfig({
  plugins: [react()],
  base: '/admin/',
  server: {
    port: 5174,
    proxy: {
      '/api': { target: process.env.ACSST_API || 'http://localhost:3000', changeOrigin: false },
    },
  },
  build: {
    chunkSizeWarningLimit: 900,
  },
});
