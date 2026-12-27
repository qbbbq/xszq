import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

const port = process.env.CLUB_PORT || '18080'
if (!/^[1-9][0-9]{0,4}$/.test(port) || Number(port) > 65535) {
  throw new Error('CLUB_PORT 必须是 1～65535 的端口')
}

export default defineConfig({
  plugins: [vue()],
  base: '/admin/',
  server: {
    host: '127.0.0.1',
    fs: { allow: ['.', '../client/assets/portraits', '../client/assets/pitch.png'] },
    proxy: { '/admin/studio/': `http://127.0.0.1:${port}`, '/admin/api': `http://127.0.0.1:${port}`, '/admin/media/': `http://127.0.0.1:${port}` },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test-setup.ts'],
  },
})
