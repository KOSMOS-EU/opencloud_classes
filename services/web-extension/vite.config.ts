import { defineConfig } from '@opencloud-eu/extension-sdk'

export default defineConfig({
  name: 'classes',
  build: {
    rollupOptions: {
      output: {
        // Match other OpenCloud extensions: no js/ prefix, no hash
        entryFileNames: 'classes.js',
        chunkFileNames: 'chunks/[name]-[hash].js',
        assetFileNames: 'assets/[name]-[hash].[ext]'
      }
    }
  }
})
