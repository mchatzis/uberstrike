import { defineConfig } from 'vite';

export default defineConfig({
  server: {
    proxy: {
      '/socket': {
        target: 'http://localhost:8080',
        ws: true,
      },
    },
  },
});
