<script setup lang="ts">
/** 工作台私有的数据来源区块。草稿和报告传入服务确认的来源，草稿可发出打开原用例的请求。 */
import { Button } from '@/components/ui/button'
import { TestDraftDataKind, type TestDraftDataSource } from '@/services/testing-types'

defineProps<{
  /** 本草稿或报告环节的来源。 */ sources: readonly TestDraftDataSource[]
  /** 父级可打开当前项目的源用例。 */ navigable?: boolean
}>()
const emit = defineEmits<{ /** 原用例 ID。 */ open: [id: string] }>()

/** 来源类别对应的展示名称。 */
const label: Record<TestDraftDataKind, string> = {
  [TestDraftDataKind.Case]: '已有用例',
  [TestDraftDataKind.Fixture]: '项目夹具',
  [TestDraftDataKind.Output]: '前序输出',
  [TestDraftDataKind.Sample]: '生成示例',
  [TestDraftDataKind.Input]: '待确认输入'
}

/** 把可展示的元数据组成一行。
 * @param source 草稿或环节来源。
 * @returns 不含运行输入的说明。
 */
function describe(source: TestDraftDataSource): string {
  return [
    source.step ? '脚本步骤 ' + source.step : '',
    !source.step && source.member ? '环节 ' + source.member : '',
    label[source.kind],
    source.name,
    source.version ? 'V' + source.version : source.revision ? '修订 ' + source.revision : '',
    source.output ? '试跑时读取 ' + source.output : '',
    source.environmentId ? '限定参考环境' : ''
  ]
    .filter(Boolean)
    .join(' · ')
}
</script>

<template>
  <details v-if="sources.length" class="rounded-md border p-2 text-xs">
    <summary class="cursor-pointer">数据来源（{{ sources.length }}）</summary>
    <ul class="mt-2 grid gap-2">
      <li
        v-for="source in sources"
        :key="[source.kind, source.step, source.member, source.assetId, source.name].join(':')"
        class="flex flex-wrap items-center justify-between gap-2"
      >
        <span class="wrap-anywhere">{{ describe(source) }}</span>
        <Button
          v-if="navigable && source.assetId"
          type="button"
          size="xs"
          variant="outline"
          @click="emit('open', source.assetId)"
          >打开原用例</Button
        >
      </li>
    </ul>
  </details>
</template>
