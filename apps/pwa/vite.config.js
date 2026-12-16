import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// App de campo (PWA) servida en /app/ por el backend Go. En desarrollo, /api se reenvía al backend.
export default defineConfig({
  plugins: [react()],
  base: '/app/',
  server: {
    port: 5175,
    proxy: { '/api': { target: process.env.ACSST_API || 'http://localhost:3000' } },
  },
});
