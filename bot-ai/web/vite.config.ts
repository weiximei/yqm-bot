import { fileURLToPath } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig, type ServerOptions } from 'vite'
import branding from '../brand/brand.json' with { type: 'json' }

/** Go API 默认端口，开发时可通过本进程的 YQM_SERVER_PORT 覆盖。 */
const serverPort = Number(process.env.YQM_SERVER_PORT ?? 8080)

/** 仅将同源 API 转发到本机 Go 服务；拒绝超出端口范围的配置。 */
if (!Number.isInteger(serverPort) || serverPort < 1 || serverPort > 65535) {
  throw new Error('YQM_SERVER_PORT 必须是 1 到 65535 之间的整数。')
}

/** 本机 Go 服务的固定 HTTP 来源。 */
const serverOrigin = `http://127.0.0.1:${serverPort}`

/** 开发和构建预览共用本机监听及同源代理设置。 */
const localServer: Pick<ServerOptions, 'host' | 'strictPort' | 'proxy'> = {
  host: '127.0.0.1',
  strictPort: true,
  proxy: {
    '/api/': {
      target: serverOrigin,
      changeOrigin: true,
      /** 已同源的浏览器请求随 Host 转发为 Go 的来源。跨来源请求保留原 Origin 供 Go 拒绝。
       * @param proxy Vite 创建的本机 HTTP 代理。
       */
      configure(proxy) {
        proxy.on('proxyReq', (outgoing, incoming) => {
          if (
            incoming.headers.host &&
            incoming.headers.origin === `http://${incoming.headers.host}`
          )
            outgoing.setHeader('Origin', serverOrigin)
        })
      }
    }
  }
}

export default defineConfig({
  plugins: [
    vue(),
    tailwindcss(),
    {
      name: 'workbench-title',
      /** 开发和构建时向 HTML 写入共用产品名称，对标题中的 HTML 字符转义。
       * @returns 添加到 head 的浏览器标题标签。
       * @throws 共用配置未提供有效名称时，停止当前页面转换并报告配置错误。
       */
      transformIndexHtml() {
        if (typeof branding.name !== 'string' || branding.name.trim() === '') {
          throw new Error('品牌配置的 name 不能为空')
        }
        const title = branding.name.replaceAll('&', '&amp;').replaceAll('<', '&lt;')
        return [{ tag: 'title', children: title, injectTo: 'head' }]
      }
    }
  ],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: { ...localServer, port: 5173 },
  preview: { ...localServer, port: 4173 }
})
