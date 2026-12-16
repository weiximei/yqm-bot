/** MCP 流水和审批共用的当前身份显示。仅在查看时读取一次，失效或失败回退稳定 ID。
 * 依赖本机目标目录，各组件生命周期独立，关闭或卸载时取消读取。名称不参与权限判断。
 * @example
 * import { useMcpActors } from '@/components/business/conversation/useMcpActors'
 * const actorLabel = useMcpActors(() => open.value)
 * const label = actorLabel({ ownerId: bot.id })
 */
import { shallowRef, watch } from 'vue'
import { centerRead, targetList, type SkillTarget } from '@/services/skill-center'

/** 为当前打开的确认单或记录面板解析执行者。
 * @param active 面板可见或确认单存在时为真。
 * @returns 给定实际目标返回当前公开名称与短 ID。目标已删除时显示完整 ID。
 */
export function useMcpActors(active: () => boolean) {
  /** 仅保留当前面板本次读取的名称，每次打开重查。 */
  const names = shallowRef<ReturnType<typeof targetList.parse>>([])
  watch(
    active,
    async (show, _, cleanup) => {
      names.value = []
      if (!show) return
      const ctl = new AbortController()
      cleanup(() => ctl.abort())
      try {
        const list = await centerRead('/targets', targetList, ctl.signal)
        if (!ctl.signal.aborted) names.value = list
      } catch {
        // 名称只作辅助信息。目录故障时用户仍可依据完整 ID 拒绝或核对。
        if (!ctl.signal.aborted) names.value = []
      }
    },
    { immediate: true }
  )
  return (actor: Pick<SkillTarget, 'ownerId' | 'memberId'>) => {
    const id = actor.memberId || actor.ownerId
    const item = names.value.find(
      ({ target }) => target.ownerId === actor.ownerId && target.memberIds?.[0] === actor.memberId
    )
    return item ? item.label + ' · ' + id.slice(0, 8) : id
  }
}
