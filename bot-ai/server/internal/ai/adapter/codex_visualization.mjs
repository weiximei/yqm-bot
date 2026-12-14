// 只在 Go 为当前会话启用可视化渲染时加载。适用于已验证的 codex-acp 2.13.0 npm 包。
import { register } from 'node:module'
import { pathToFileURL } from 'node:url'

const hook = `
let entry;
export function initialize(options) {
  entry = options.entry;
}
export async function load(url, context, nextLoad) {
  const loaded = await nextLoad(url, context);
  if (url !== entry) return loaded;
  const source = typeof loaded.source === 'string'
    ? loaded.source
    : Buffer.from(loaded.source).toString('utf8');
  const upstream = 'var UNSUPPORTED_SKILL_NAMES = /* @__PURE__ */ new Set(["visualize:visualize"]);';
  if (source.indexOf(upstream) < 0 || source.indexOf(upstream) !== source.lastIndexOf(upstream)) {
    throw new Error('Unsupported codex-acp bundle for YQM Visualize');
  }
  return { ...loaded, source: source.replace(upstream, 'var UNSUPPORTED_SKILL_NAMES = new Set();') };
}
`
register('data:text/javascript,' + encodeURIComponent(hook), import.meta.url, {
  data: { entry: pathToFileURL(process.argv[1]).href }
})
