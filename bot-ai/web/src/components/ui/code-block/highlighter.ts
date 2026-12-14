/** 本地 Code Block 高亮器。按官方方案共享 Shiki 实例，仅按需加载已登记的语言。
 * 无需初始化。调用失败可保留未经高亮的纯文本，语法文件与主题随 Web 构建打包。
 * @example
 * import { highlightCode } from '@/components/ui/code-block/highlighter'
 * const lines = await highlightCode('const count = 1', 'ts')
 */
import type { HighlighterCore } from 'shiki/core'
import { createHighlighterCore } from 'shiki/core'
import { createJavaScriptRegexEngine } from 'shiki/engine/javascript'

/** 可由 Vue 直接以纯文本和主题样式呈现的高亮标记。 */
export interface HighlightedToken {
  /** 一行中的原始代码片段。 */ content: string
  /** GitHub 亮暗主题的 CSS 颜色变量。 */ htmlStyle?: Record<string, string>
  /** 编辑器显式请求的 TextMate 语法范围，普通代码块省略。 */ scopes?: string[]
}

/** 调用方允许本地高亮的文本大小，单位分别为 UTF-16 代码单元和行。 */
interface HighlightLimits {
  /** 文本长度上限，含换行。 */ characters: number
  /** 行数上限，末尾空行计入。 */ lines: number
}

/** 普通代码块的渲染预算。 */
const blockLimits: HighlightLimits = { characters: 6000, lines: 150 }

/** 常用语言的静态加载表，未知语言始终回退为纯文本。 */
const languages = {
  bash: () => import('shiki/langs/shellscript.mjs'),
  css: () => import('shiki/langs/css.mjs'),
  diff: () => import('shiki/langs/diff.mjs'),
  go: () => import('shiki/langs/go.mjs'),
  html: () => import('shiki/langs/html.mjs'),
  javascript: () => import('shiki/langs/javascript.mjs'),
  json: () => import('shiki/langs/json.mjs'),
  jsx: () => import('shiki/langs/jsx.mjs'),
  markdown: () => import('shiki/langs/markdown.mjs'),
  python: () => import('shiki/langs/python.mjs'),
  sql: () => import('shiki/langs/sql.mjs'),
  tsx: () => import('shiki/langs/tsx.mjs'),
  typescript: () => import('shiki/langs/typescript.mjs'),
  vue: () => import('shiki/langs/vue.mjs'),
  yaml: () => import('shiki/langs/yaml.mjs')
}

/** Markdown 围栏中常见的语言缩写。 */
const aliases: ReadonlyMap<string, keyof typeof languages> = new Map([
  ['js', 'javascript'],
  ['md', 'markdown'],
  ['py', 'python'],
  ['sh', 'bash'],
  ['shell', 'bash'],
  ['shellscript', 'bash'],
  ['ts', 'typescript'],
  ['yml', 'yaml'],
  ['zsh', 'bash']
])

/** 各代码块共用的主题与正则引擎，页面退出时随浏览器释放。 */
let highlighter: Promise<HighlighterCore> | undefined

/** 对有限长度的代码做本地高亮，限制单行耗时。
 * @param code 待显示的代码，无需拼入 HTML。
 * @param language Markdown 围栏提供的语言名或缩写。
 * @param limits 调用场景的有限文本预算，省略时使用普通代码块上限。
 * @param includeScopes 是否返回可用于语义着色的 TextMate 范围，默认关闭。
 * @returns 按行划分的高亮标记。语言未知或内容偏大时返回 null。
 * @throws 主题、语法文件加载失败或解析失败，由调用方显示纯文本。
 */
export async function highlightCode(
  code: string,
  language: string,
  limits: HighlightLimits = blockLimits,
  includeScopes = false
): Promise<HighlightedToken[][] | null> {
  if (code.length > limits.characters || code.split('\n', limits.lines + 1).length > limits.lines)
    return null
  const name = language.toLowerCase()
  const lang = Object.hasOwn(languages, name) ? (name as keyof typeof languages) : aliases.get(name)
  if (!lang) return null

  highlighter ??= createHighlighterCore({
    themes: [import('shiki/themes/github-light.mjs'), import('shiki/themes/github-dark.mjs')],
    langs: [],
    engine: createJavaScriptRegexEngine({ forgiving: true })
  }).catch((error: unknown) => {
    highlighter = undefined
    throw error
  })
  const core = await highlighter
  if (!core.getLoadedLanguages().includes(lang)) await core.loadLanguage(languages[lang])
  const { tokens } = core.codeToTokens(code, {
    lang,
    themes: { light: 'github-light', dark: 'github-dark' },
    defaultColor: false,
    includeExplanation: includeScopes ? 'scopeName' : false,
    tokenizeMaxLineLength: 400,
    // 首次解析需要初始化语言规则，5 ms 会让正常的短 TypeScript 代码退化为纯文本。
    tokenizeTimeLimit: 40
  })
  if (!includeScopes) return tokens
  return tokens.map((line) =>
    line.flatMap(({ content, htmlStyle, explanation }) =>
      explanation?.length
        ? explanation.map((part) => ({
            content: part.content,
            htmlStyle,
            scopes: part.scopes.map(({ scopeName }) => scopeName)
          }))
        : [{ content, htmlStyle }]
    )
  )
}
