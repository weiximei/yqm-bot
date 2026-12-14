import { BotAvatarKind } from '../../types'
import researcher from '@/assets/bot/portraits/researcher.png'
import writer from '@/assets/bot/portraits/writer.png'
import developer from '@/assets/bot/portraits/developer.png'
import designer from '@/assets/bot/portraits/designer.png'
import coordinator from '@/assets/bot/portraits/coordinator.png'
import advisor from '@/assets/bot/portraits/advisor.png'

/** 角色原图裁切契约；坐标是格子索引，百分比由 BotAvatar 统一换算。 */
interface BotAvatarOption {
  /** 稳定的角色 ID。 */ readonly id: BotAvatarKind
  /** 面向用户的角色名称。 */ readonly label: string
  /** 零起始列索引，原图 0–2，扩展图 0–3。 */ readonly x: number
  /** 零起始行索引，原图 0–1，扩展图 0–2。 */ readonly y: number
  /** true 使用 4×3 扩展原图；false 使用 3×2 原图。 */ readonly extra: boolean
}

/** 独立方形手绘头像资源，与立体头像共用显示容器。 */
interface BotPortraitOption {
  /** 稳定的角色 ID。 */ readonly id: BotAvatarKind
  /** 面向用户的角色名称。 */ readonly label: string
  /** 原始 PNG 的构建资源路径。 */ readonly source: string
}

/** Figma 手绘头像角色，与裁切图册共同由头像组件读取。 */
export const portraitOptions = [
  { id: BotAvatarKind.PortraitResearcher, label: '研究员', source: researcher },
  { id: BotAvatarKind.PortraitWriter, label: '写作者', source: writer },
  { id: BotAvatarKind.PortraitDeveloper, label: '开发者', source: developer },
  { id: BotAvatarKind.PortraitDesigner, label: '设计师', source: designer },
  { id: BotAvatarKind.PortraitCoordinator, label: '协调机器人', source: coordinator },
  { id: BotAvatarKind.PortraitAdvisor, label: '顾问', source: advisor }
] as const satisfies readonly BotPortraitOption[]

/** 角色注册表由 BotAvatar 与选择器共同消费，按 ID 匹配，无匹配由组件显示缺图占位。
 * 只保存裁切元数据，不读取图片字节、不创建订阅；扩展角色须同步枚举、原图和本表。
 * @example
 * import { avatarOptions } from '@/pages/bot/blocks/shared/avatars'
 * import { BotAvatarKind } from '@/pages/bot/types'
 * const moon = avatarOptions.find((avatar) => avatar.id === BotAvatarKind.Moon)
 * // moon?.label 为“月芽”，渲染仍通过 BotAvatar。
 */
/** 每个头像的语义名称和原图裁切；百分比相对容器，不修改原素材。 */
export const avatarOptions = [
  { id: BotAvatarKind.Research, label: '蓝团', x: 0, y: 0, extra: false },
  { id: BotAvatarKind.Writer, label: '紫云', x: 1, y: 0, extra: false },
  { id: BotAvatarKind.Builder, label: '绿方', x: 2, y: 0, extra: false },
  { id: BotAvatarKind.Planner, label: '橙角', x: 0, y: 1, extra: false },
  { id: BotAvatarKind.General, label: '星团', x: 1, y: 1, extra: false },
  { id: BotAvatarKind.Moon, label: '月芽', x: 0, y: 0, extra: true },
  { id: BotAvatarKind.Rock, label: '蓝岩', x: 1, y: 0, extra: true },
  { id: BotAvatarKind.Peaks, label: '双峰', x: 2, y: 0, extra: true },
  { id: BotAvatarKind.Berry, label: '莓滴', x: 3, y: 0, extra: true },
  { id: BotAvatarKind.Heart, label: '心动', x: 0, y: 1, extra: true },
  { id: BotAvatarKind.Clover, label: '幸运', x: 1, y: 1, extra: true },
  { id: BotAvatarKind.Bean, label: '豆豆', x: 2, y: 1, extra: true },
  { id: BotAvatarKind.Star, label: '星芒', x: 3, y: 1, extra: true },
  { id: BotAvatarKind.Arch, label: '拱拱', x: 0, y: 2, extra: true },
  { id: BotAvatarKind.Diamond, label: '橙钻', x: 1, y: 2, extra: true },
  { id: BotAvatarKind.Wave, label: '浪尖', x: 2, y: 2, extra: true },
  { id: BotAvatarKind.Cloud, label: '云团', x: 3, y: 2, extra: true }
] as const satisfies readonly BotAvatarOption[]
