import { defineConfig } from '@opencloud-eu/extension-sdk'

export default defineConfig({
  name: 'classes',
  build: {
    rollupOptions: {
      output: {
        entryFileNames: 'js/classes-[hash].js',
        chunkFileNames: 'js/chunks/[name]-[hash].js',
        assetFileNames: 'assets/[name]-[hash].[ext]'
      }
    }
  }
})
