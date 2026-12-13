import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  // fs.allow: the in-app tutorial imports ../TUTORIAL.md
  server: { proxy: { '/api': 'http://localhost:8080' }, fs: { allow: ['..'] } },
  build: { chunkSizeWarningLimit: 800 },
});
