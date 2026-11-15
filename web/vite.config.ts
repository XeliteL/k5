import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

//   GATEWAY_URL=http://localhost:8088 make web-dev
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', '')
  return {
    plugins: [react()],
    server: {
      port: 5173,
      proxy: {
        '/api': { target: env.GATEWAY_URL || 'http://localhost:8080', changeOrigin: true },
      },
    },
  }
})
