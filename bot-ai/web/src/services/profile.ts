/** 本机资料的同源请求。Go 保存显示名和版本，浏览器负责展示。
 * @example
 * import { readProfile } from '@/services/profile'
 * const profile = await readProfile(signal)
 */
import { Method, object, request } from './local-request'

/** 本机资料，不与服务商账号绑定。 */
export interface PersonalProfile {
  /** 可选本机名称。 */ name: string
  /** 乐观锁版本。 */ version: number
}

/** 校验本机个人资料。
 * @param raw Go 响应。
 * @returns 保存版本和可读名称。
 * @throws 格式错误。
 */
function parseProfile(raw: unknown): PersonalProfile {
  const data = object(raw)
  if (typeof data?.name !== 'string' || typeof data.version !== 'number')
    throw new Error('个人资料响应无效')
  return { name: data.name, version: data.version }
}

/** 读取当前本机资料。
 * @param signal 调用生命周期。
 * @returns 本机资料或初始值。
 * @throws 请求或格式错误。
 */
export async function readProfile(signal: AbortSignal): Promise<PersonalProfile> {
  return parseProfile(await request('/api/v1/profile', Method.Get, signal))
}

/** 保存本机资料，Go 校验版本。
 * @param value 本机资料编辑副本。
 * @param signal 调用生命周期。
 * @returns 已生效资料。
 * @throws 提交冲突、网络或格式错误。
 */
export async function saveProfile(
  value: PersonalProfile,
  signal: AbortSignal
): Promise<PersonalProfile> {
  return parseProfile(await request('/api/v1/profile', Method.Put, signal, value))
}
