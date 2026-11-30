import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

export default defineConfig({ assetsInlineLimit: 0, base: './', plugins: [vue()] })
