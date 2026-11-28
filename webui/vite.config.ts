import fs from 'fs'
import path from 'path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { TanStackRouterVite } from '@tanstack/router-vite-plugin'
import { defineConfig, type Plugin } from 'vite'

// emojibaseData serves the English emojibase-data files the emoji picker
// (frimousse) loads, under emojibase/ in the web UI, so it never fetches them
// from a third-party CDN. See EMOJIBASE_URL in components/ui/emoji-picker.
function emojibaseData(): Plugin {
  const files = ['en/data.json', 'en/messages.json']
  const dir = path.resolve(__dirname, 'node_modules/emojibase-data')
  return {
    name: 'emojibase-data',
    configureServer(server) {
      server.middlewares.use(`${server.config.base}emojibase/`, (req, res, next) => {
        const file = req.url?.slice(1).split('?')[0] ?? ''
        if (!files.includes(file)) return next()
        res.setHeader('Content-Type', 'application/json')
        fs.createReadStream(path.join(dir, file)).pipe(res)
      })
    },
    generateBundle() {
      for (const file of files) {
        this.emitFile({
          type: 'asset',
          fileName: `emojibase/${file}`,
          source: fs.readFileSync(path.join(dir, file)),
        })
      }
    },
  }
}

// https://vite.dev/config/
export default defineConfig({
  base: '/ui/',
  plugins: [TanStackRouterVite(), react(), tailwindcss(), emojibaseData()],
  build: {
    outDir: '../internal/server/webui',
    emptyOutDir: true,
    // The app ships as a single bundle (no route/vendor code-splitting yet),
    // so the entry chunk exceeds Rollup's default 500 kB warning threshold.
    // Raise the limit to silence the warning until code-splitting is added.
    chunkSizeWarningLimit: 1500,
  },
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    allowedHosts: true,
    proxy: {
      // Proxy Connect RPC requests to the backend server
      '/gritz.v1.GritzService': {
        target: 'http://localhost:6464',
        changeOrigin: true,
      },
      '/auth': {
        target: 'http://localhost:6464',
        changeOrigin: true,
      },
      '/events': {
        target: 'http://localhost:6464',
        changeOrigin: true,
      },
      // Shell attach WebSocket (/shell/attach). ws:true proxies the upgrade;
      // changeOrigin is intentionally omitted so the forwarded Host stays
      // localhost:5173 and matches the browser's Origin — coder/websocket's
      // default accept check rejects a mismatch, and the backend sets no
      // InsecureSkipVerify/OriginPatterns.
      '/shell': {
        target: 'http://localhost:6464',
        ws: true,
      },
    },
  },
})
