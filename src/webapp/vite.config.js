import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
import svgr from 'vite-plugin-svgr';
import { DEFAULT_LOCAL_API_BASE } from './src/utils/constants.js';

export default defineConfig(({ command }) => ({
  // BrowserRouter is used on localhost, so dev assets must resolve from the
  // origin root when a nested URL is refreshed. Production output keeps
  // relative URLs because it is also published beneath IPFS gateway paths.
  base: command === 'serve' ? '/' : './',
  plugins: [react({ include: /\.[jt]sx?$/ }), svgr({ include: '**/*.svg?react' })],
  // CRA allowed JSX in .js files; keep those source files working while moving
  // the build pipeline to Vite.
  esbuild: { loader: 'jsx', include: /src\/.*\.js$/, exclude: [] },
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
