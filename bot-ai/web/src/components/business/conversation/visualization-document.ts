/** 聊天可视化 iframe 的独立 HTML 包装。调用方必须使用 sandbox="allow-scripts"，
 * 并在接收消息时核对实际 iframe 的 WindowProxy。片段脚本不接触工作台 DOM。
 * @example
 * import { visualizationDocument } from './visualization-document'
 * const srcdoc = visualizationDocument(archivedFragment)
 */

/** 原版 Visualize 使用的静态脚本和样式来源。连接、表单、子页面均按默认策略关闭。 */
const libraries =
  'https://cdnjs.cloudflare.com https://esm.sh https://cdn.jsdelivr.net https://unpkg.com https://persistent.oaistatic.com/plugins/visualize/'
/** 只允许片段脚本、静态资源和图片数据；不授予同源能力。 */
const policy = [
  "default-src 'none'",
  "base-uri 'none'",
  "form-action 'none'",
  "script-src 'unsafe-inline' " + libraries,
  "style-src 'unsafe-inline' " +
    libraries +
    ' https://fonts.googleapis.com https://fonts.bunny.net',
  'font-src data: https://fonts.gstatic.com https://fonts.bunny.net',
  'img-src data: blob: ' + libraries
].join('; ')

/** 隔离文档默认样式，接收工作台语义色并随主题更新。 */
const stylesheet = `
:root { color-scheme: light dark; color: var(--foreground, CanvasText); background: var(--background, Canvas);
  font-family: system-ui, sans-serif; font-size: 14px;
  --text: var(--foreground, CanvasText);
  --secondary: var(--muted-foreground, GrayText);
  --color-text-primary: var(--text);
  --color-text-secondary: var(--secondary);
  --color-background-primary: var(--background, Canvas);
  --color-border-primary: var(--border, GrayText); }
:root[data-theme=light] { color-scheme: light; }
:root[data-theme=dark] { color-scheme: dark; }
*, *::before, *::after { box-sizing: border-box; }
body { margin: 0; padding: 12px; }
svg, canvas, img { max-width: 100%; }
button, input, select { font: inherit; }
.btn, .nav-link, .form-control, .form-select {
  color: inherit; background: var(--muted, ButtonFace);
  border: 1px solid var(--border, GrayText); border-radius: .5rem;
  min-height: 2rem; padding-inline: .75rem;
}
.btn, .nav-link { cursor: pointer; }
.btn-primary, .btn[aria-pressed=true], .nav-link[aria-selected=true], .nav-link.active {
  color: var(--primary-foreground, HighlightText); background: var(--primary, Highlight);
}
.nav, .viz-controls { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; }
.card { padding: .75rem; border: 1px solid var(--border, GrayText); border-radius: .5rem; }
.text-muted { color: var(--secondary); }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
`

/** 在片段前初始化有限的本地状态接口、主题更新和有界可测高度。 */
const bootstrap = `
(() => {
  let state = null;
  window.openai = {
    get widgetState() { return state; },
    async setWidgetState({ modelContent = null, privateContent = null } = {}) {
      state = { modelContent, privateContent };
    },
  };
  addEventListener('message', ({ source, data }) => {
    if (source !== parent || data?.type !== 'yqm-visualization-theme') return;
    if (data.mode !== 'light' && data.mode !== 'dark') return;
    document.documentElement.dataset.theme = data.mode;
    for (const [key, value] of Object.entries(data.colors)) {
      document.documentElement.style.setProperty(key, value);
    }
  });
  addEventListener('DOMContentLoaded', () => {
    const report = () => parent.postMessage({
      type: 'yqm-visualization-height',
      height: Math.ceil(document.body.getBoundingClientRect().height),
    }, '*');
    new ResizeObserver(report).observe(document.body);
    report();
  });
})();
`

/** 包装已归档片段。CSP 必须位于任何模型输出之前。
 * @param fragment 来自当前可视化 ID 的不可信 HTML。
 * @returns 只能给隔离 iframe 使用的文档。
 */
export function visualizationDocument(fragment: string): string {
  return (
    '<!doctype html><html><head><meta charset="utf-8"><meta name="referrer" content="no-referrer">' +
    '<meta http-equiv="Content-Security-Policy" content="' +
    policy +
    '"><style>' +
    stylesheet +
    '</style><script>' +
    bootstrap +
    '</script></head><body>' +
    fragment +
    '</body></html>'
  )
}
