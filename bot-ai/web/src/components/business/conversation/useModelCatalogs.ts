/** 模型切换器订阅全局目录，仅在当前模型的档位尚未确认时安排补查。
 * @example
 * import { useModelCatalogs } from './useModelCatalogs'
 * const { probes, models, retry } = useModelCatalogs(preload, target)
 */
import { computed, watch, type Ref } from 'vue'
import { modelCatalogKey as catalogKey, useModelCatalogsStore } from '@/stores/model-catalogs'
import type { ModelChoice } from './model-choice'

export { modelConnectionKey, ModelCatalogState } from '@/stores/model-catalogs'

/** 根据菜单当前选择获得目录缓存键。
 * @param choice 当前检视的连接和模型。
 * @returns 对应全局目录的缓存键。
 */
export function modelCatalogKey(choice: ModelChoice): string {
  return catalogKey(choice, choice.preferences.model)
}

/** 订阅已预读的目录。只有模型项缺失时才补查；在途的全批请求优先复用。
 * @param enabled 当前对话是否允许使用模型切换器。
 * @param target 菜单选中的模型，菜单关闭时为空。
 * @returns 全局目录状态、各连接模型及显式重试入口。
 */
export function useModelCatalogs(
  enabled: Readonly<Ref<boolean>>,
  target: Readonly<Ref<ModelChoice | undefined>>
) {
  /** 由工作台启动和已启用连接快照统一初始化的模型目录。 */
  const store = useModelCatalogsStore()
  /** 当前要补查的模型。全批在途时等待它先发布目录。 */
  const needed = computed(() => {
    const choice = target.value
    if (enabled.value && choice && !store.preloading(choice)) return modelCatalogKey(choice)
  })

  watch(needed, async (key) => {
    const choice = target.value
    if (key && choice) await store.ensure(choice, choice.preferences.model)
  })

  /** 用户再次打开目录或点击重试时补查失败项。
   * @param choice 要重试的模型及连接。
   * @returns 查询已完成或已交给当前执行者。
   */
  async function retry(choice?: ModelChoice): Promise<void> {
    if (choice && enabled.value) await store.ensure(choice, choice.preferences.model, true)
  }

  return { probes: store.probes, models: store.models, retry }
}
