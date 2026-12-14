<script setup lang="ts">
/** 个人菜单的本机资料弹窗。Go 负责保存版本，厂商认证仍由工具处理。 */
import { onScopeDispose, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { readProfile, saveProfile, type PersonalProfile } from '@/services/profile'

/** 可见性由全局应用外壳控制。 */
const open = defineModel<boolean>('open', { default: false })
/** 资料读取或保存结束后通知个人菜单。 */
const emit = defineEmits<{ /** 本机显示名称。 */ profile: [name: string] }>()
/** 组件生命周期取消。 */ const life = new AbortController()
onScopeDispose(() => life.abort())
/** Go 最后确认过的版本。 */ const saved = ref<PersonalProfile>()
/** 用户正在编辑的名称。 */ const name = ref('')
/** 请求处理时禁用写入。 */ const busy = ref(false)
/** 可见的操作失败。 */ const error = ref('')

/** 打开时读取已保存的本机资料。
 * @returns 读取结束。
 */
async function load(): Promise<void> {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const current = await readProfile(life.signal)
    if (!life.signal.aborted) {
      saved.value = current
      name.value = current.name
      emit('profile', current.name)
    }
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法读取本机资料'
  } finally {
    busy.value = false
  }
}

/** 显式保存名称并关闭，失败保留本次编辑。
 * @returns 保存回执处理完成。
 */
async function save(): Promise<void> {
  if (!saved.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const updated = await saveProfile({ ...saved.value, name: name.value }, life.signal)
    if (!life.signal.aborted) {
      saved.value = updated
      emit('profile', updated.name)
      open.value = false
    }
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法保存本机资料'
  } finally {
    busy.value = false
  }
}

/** 将关闭后的键盘焦点交还个人菜单。
 * @param event Reka 关闭自动聚焦事件。
 */
function restoreFocus(event: Event): void {
  event.preventDefault()
  document.querySelector<HTMLElement>('[aria-label="个人菜单"]')?.focus()
}

watch(
  open,
  (visible) => {
    if (visible) return load()
  },
  { immediate: true }
)
</script>
<template>
  <Dialog v-model:open="open">
    <DialogContent class="bot-portal" @close-auto-focus="restoreFocus">
      <DialogTitle>本机账户</DialogTitle>
      <DialogDescription
        >保存此工作台的显示名称。Codex 和 Claude Code 的登录状态可在公共 AI
        设置中检查。</DialogDescription
      >
      <form class="grid gap-3" @submit.prevent="save">
        <label for="local-profile-name" class="text-sm">显示名称</label>
        <Input
          id="local-profile-name"
          v-model="name"
          :maxlength="40"
          :disabled="busy || !saved"
          placeholder="本地工作台"
        />
        <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
        <div class="flex justify-end gap-2">
          <Button
            v-if="!saved && error"
            type="button"
            variant="outline"
            :disabled="busy"
            @click="load"
            >重新读取</Button
          >
          <Button type="button" variant="ghost" :disabled="busy" @click="open = false">取消</Button>
          <Button type="submit" :disabled="busy || !saved">{{
            busy ? '正在处理…' : '保存资料'
          }}</Button>
        </div>
      </form>
    </DialogContent>
  </Dialog>
</template>
