import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';
import tailwindcss from '@tailwindcss/vite';
import { fileURLToPath, URL } from 'node:url';
import path from 'node:path';
import { devhubSkillZipPlugin } from './vite-plugin-skill-zip';

const skillDir = path.resolve(fileURLToPath(new URL('.', import.meta.url)), '../skills/devhub');

export default defineConfig({
  plugins: [vue(), tailwindcss(), devhubSkillZipPlugin(skillDir)],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    port: 13000,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:19080',
        changeOrigin: true,
      },
      '/mcp': {
        target: 'http://127.0.0.1:19080',
        changeOrigin: true,
      },
    },
  },
});
