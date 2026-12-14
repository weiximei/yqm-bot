/** CLI 普通表单的公开类型和验证。只接收 Go 已投影的字段，不解释远程模板或 HTML。
 * @example const form = decodeNativeForm(frame.question.form)
 */
import { object } from './local-request'

/** CLI 表单字段的交互控件和回复类型。 */
export enum NativeFieldType {
  /** 单行文本或字符串选项。 */ String = 'string',
  /** 整数。 */ Integer = 'integer',
  /** 普通数值。 */ Number = 'number',
  /** 是或否。 */ Boolean = 'boolean',
  /** 多选字符串。 */ Array = 'array'
}

/** 表单字段的实际 JSON 值。 */
export type NativeFieldValue = string | number | boolean | string[]

/** 使用字段键提交当前问题的答案。 */
export type NativeFormAnswer = Record<string, NativeFieldValue>

/** 枚举单项的原始值和界面文案。 */
interface NativeFormOption {
  /** CLI 识别的值，可为空字符串。 */ value: string
  /** 可选的人类可读标签。 */ title: string
}

/** 已经 Go 投影的单个表单字段。 */
export interface NativeFormField {
  /** CLI 绑定此次输入的键。 */ id: string
  /** 字段的 JSON 类型。 */ type: NativeFieldType
  /** 面向用户的字段名。 */ title: string
  /** 可选输入提示。 */ description?: string
  /** 提交时是否需要提供此字段。 */ required: boolean
  /** CLI 声明的默认值。 */ default?: NativeFieldValue
  /** 单选或多选时的实际候选项。 */ options?: NativeFormOption[]
}

/** 一次用户可明确提交或跳过的普通表单。 */
export interface NativeForm {
  /** 按 Go 提供的稳定顺序展示，空列表仅请求确认提示。 */ fields: NativeFormField[]
}

/** 验证表单和字段的有界结构，供原生流解码使用。
 * @param raw Go 流中未经验证的表单值。
 * @returns 可渲染的表单。
 * @throws 收到异常字段时抛错。
 */
export function decodeNativeForm(raw: unknown): NativeForm {
  const fields = object(raw)?.fields
  if (
    !Array.isArray(fields) ||
    fields.length > 12 ||
    !fields.every(isNativeFormField) ||
    new Set(fields.map((field) => field.id)).size !== fields.length
  ) {
    throw new Error('CLI 表单格式无效')
  }
  return { fields }
}

/** 校验单项投影的 JSON 类型、展示值和默认值。
 * @param raw 流中的未知字段。
 * @returns 与可用控件一致时为真。
 */
function isNativeFormField(raw: unknown): raw is NativeFormField {
  const field = object(raw)
  return (
    !!field &&
    typeof field.id === 'string' &&
    !!field.id &&
    field.id.length <= 120 &&
    typeof field.title === 'string' &&
    typeof field.required === 'boolean' &&
    Object.values(NativeFieldType).some((value) => value === field.type) &&
    (field.description === undefined || typeof field.description === 'string') &&
    (field.options === undefined ||
      (Array.isArray(field.options) &&
        field.options.length <= 32 &&
        field.options.every(isNativeFormOption))) &&
    (field.default === undefined || isNativeFieldValue(field.type, field.default))
  )
}

/** 校验候选项的原始值及标题。
 * @param raw 从 Go 收到的选项。
 * @returns 可作为字符串选项时为真。
 */
function isNativeFormOption(raw: unknown): raw is NativeFormOption {
  const option = object(raw)
  return typeof option?.title === 'string' && typeof option.value === 'string'
}

/** 检查默认值的 JSON 类型，不接收无限值或非字符串数组。
 * @param type 字段使用的枚举值。
 * @param value CLI 给出的默认值。
 * @returns 默认值可以用于该类型时为真。
 */
function isNativeFieldValue(type: unknown, value: unknown): value is NativeFieldValue {
  switch (type) {
    case NativeFieldType.String:
      return typeof value === 'string'
    case NativeFieldType.Integer:
      return Number.isSafeInteger(value)
    case NativeFieldType.Number:
      return Number.isFinite(value)
    case NativeFieldType.Boolean:
      return typeof value === 'boolean'
    case NativeFieldType.Array:
      return (
        Array.isArray(value) &&
        value.length <= 32 &&
        value.every((item) => typeof item === 'string')
      )
    default:
      return false
  }
}
