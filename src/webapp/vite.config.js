import { defineConfig } from 'vitest/config';
import { transformWithOxc } from 'vite';
import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import svgr from 'vite-plugin-svgr';
import { DEFAULT_LOCAL_API_BASE } from './src/utils/constants.js';

const sourceDirectory = fileURLToPath(new URL('./src/', import.meta.url)).replaceAll('\\', '/');
const javascriptJSX = {
  name: 'bonafile-jsx-in-js',
  enforce: 'pre',
  transform(code, id) {
    const filename = id.split('?')[0];
    if (!filename.startsWith(sourceDirectory) || !filename.endsWith('.js')) return null;
    return transformWithOxc(code, filename, { lang: 'jsx', jsx: { runtime: 'automatic' } });
  },
};

export default defineConfig(({ command }) => ({
  // BrowserRouter is used on localhost, so dev assets must resolve from the
  // origin root when a nested URL is refreshed. Production output keeps
  // relative URLs because it is also published beneath IPFS gateway paths.
  base: command === 'serve' ? '/' : './',
  plugins: [javascriptJSX, react({ include: /\.[jt]sx?$/ }), svgr({ include: '**/*.svg?react' })],
  optimizeDeps: { rolldownOptions: { moduleTypes: { '.js': 'jsx' } } },
  build: { outDir: process.env.BUILD_PATH || 'build', emptyOutDir: true },
  server: {
    host: '127.0.0.1',
    proxy: { '/api': { target: DEFAULT_LOCAL_API_BASE, ws: true } },
  },
  test: {
    environment: 'jsdom',
    globals: true,
  },
}));
