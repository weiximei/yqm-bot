<script setup lang="ts">
/** 设置页私有测试区。开关经 Go 确认后更新，单窗口独立偏好仍在原入口管理。无 Props、事件、公开方法和插槽。 */
import { onMounted, onScopeDispose, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { testing } from '@/services/testing'

/** 已保存的全局开关，读取前不假设默认值。 */
const enabled = ref<boolean>()
/** 保存尚未确认。 */
const busy = ref(false)
/** 可重试的请求失败提示。 */
const error = ref('')
/** 区块卸载时撤销读取与本地等待。 */
const life = new AbortController()
onScopeDispose(() => life.abort())

/** 从本机服务读取真实开关。
 * @returns 读取结束，失败时显示重试。
 */
async function load(): Promise<void> {
  try {
    const result = await testing.settings(life.signal)
    if (!life.signal.aborted) {
      enabled.value = result.autoCollect
      error.value = ''
    }
  } catch {
    if (!life.signal.aborted) error.value = '无法读取开发需求自动收集设置。'
  }
}
onMounted(load)

/** 仅在服务确认后显示新设置。
 * @param value 用户选择的开关。
 * @returns 写入确认结束，失败时保留原状态。
 */
async function save(value: boolean): Promise<void> {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const result = await testing.saveSettings(value, life.signal)
    if (!life.signal.aborted) enabled.value = result.autoCollect
  } catch {
    if (!life.signal.aborted) error.value = '无法保存设置，仍保留原来的收集状态。'
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}
</script>

<template>
  <section class="settings-stack" aria-label="AI 测试设置">
    <article class="settings-card flex flex-wrap items-center justify-between gap-3 p-4">
      <div class="grid gap-1">
        <h3>开发需求自动收集</h3>
        <p class="settings-caption">关联测试任务后，Bot 和 Agent 聊天可自动收集明确确认的规则。</p>
      </div>
      <div class="flex items-center gap-3">
        <p
          class="rounded px-1.5"
          :class="enabled ? 'bg-success/10 text-success' : 'text-muted-foreground'"
        >
          {{ enabled === undefined ? '等待读取' : enabled ? '全局已开启' : '全局已关闭' }}
        </p>
        <Switch
          :model-value="enabled ?? false"
          :disabled="busy || enabled === undefined"
          aria-label="开发需求自动收集"
          @update:model-value="save"
        />
      </div>
    </article>
    <section class="settings-card divide-y divide-border px-4">
      <h3 class="py-2">生效范围</h3>
      <div class="flex flex-wrap items-center justify-between gap-2 py-2">
        <div>
          <p>窗口设置</p>
          <p class="settings-caption">
            窗口默认跟随全局，可在「需求与测试」中单独关闭当前窗口的自动收集。
          </p>
        </div>
        <span class="settings-caption">默认跟随</span>
      </div>
      <div class="py-2">
        <p>原生终端</p>
        <p class="settings-caption">原生终端缺少结构化来源时，通过补录记录需求。</p>
      </div>
    </section>
    <div v-if="error" role="alert" class="settings-caption text-danger">
      {{ error }}<Button size="xs" variant="ghost" @click="load">重新读取</Button>
    </div>
    <p v-else class="settings-caption" role="status">开关即时保存到本机服务。各窗口可单独关闭。</p>
  </section>
</template>
