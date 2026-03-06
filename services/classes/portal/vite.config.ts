import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { resolve } from 'path'

export default defineConfig({
  plugins: [vue()],
  base: '/portal/',
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
    },
  },
  server: {
    proxy: {
      '/portal/login': 'http://localhost:9181',
      '/portal/logout': 'http://localhost:9181',
      '/portal/api': 'http://localhost:9181',
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})
