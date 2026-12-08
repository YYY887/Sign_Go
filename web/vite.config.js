import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { writeFileSync } from 'node:fs'

export default defineConfig({
  plugins: [vue(), {
    name: 'keep-go-embed-placeholder',
    closeBundle() {
      writeFileSync(new URL('./dist/.gitkeep', import.meta.url), '')
    },
  }],
  server: { proxy: { '/api': 'http://127.0.0.1:8080' } },
})
