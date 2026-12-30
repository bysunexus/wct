import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// 开发模式：`npm run dev` 在 5173 端口启动，并把 /api 代理到本地后端 127.0.0.1:8088。
// 生产模式：`npm run build` 产出到 web/dist，由 `make web` 复制到 internal/webui/dist 并内嵌进 Go 二进制。
export default defineConfig({
  plugins: [react()],
  base: './',
  server: {
    port: 5173,
    host: '127.0.0.1',
    proxy: {
      '/api': { target: 'http://127.0.0.1:8088', changeOrigin: false },
    },
  },
  build: { outDir: 'dist', sourcemap: false, chunkSizeWarningLimit: 2000 },
})
