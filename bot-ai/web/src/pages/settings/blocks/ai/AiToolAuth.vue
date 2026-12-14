<script setup lang="ts">
/** AI 设置私有认证区，用户启动原生 CLI 登录，轮询 Go 状态并在终态通知父级复查。 */
import { onUnmounted, ref } from 'vue'
import { Button } from '@/components/ui/button'
import {
  cancelToolLogin,
  logoutTool,
  openClaudeLoginTerminal,
  readToolLogin,
  startToolLogin,
  ToolLoginState,
  type ToolLogin
} from '@/services/ai-tool-auth'
import { AiProvider } from '@/pages/bot/types'

/** 每次只管理一个明确品牌，父级按品牌重新挂载。 */
const props = defineProps<{
  /** 支持原生登录的已注册品牌。 */ provider: AiProvider
  /** 已保存的命名连接，空值使用品牌配置。 */ profileId?: string
}>()
/** 认证命令完成后由共有诊断入口重新复查。 */
const emit = defineEmits<{ /** 状态需要复查。 */ check: [] }>()
/** 登录、退出与本机页面生命周期绑定。 */
const life = new AbortController()
/** 待轮询的随机登录身份。 */
let activeId = ''
/** 有界的单次状态轮询，收到响应后再安排下一次。 */
let timer: number | undefined
/** 浏览器当前显示的原生 CLI 等待状态。 */
const flow = ref<ToolLogin>()
/** 正在开始、取消或退出。 */
const busy = ref(false)
/** 用户须确认共享账号影响，默认不选。 */
const confirming = ref(false)
/** 接口失败时的可见状态。 */
const error = ref('')
/** 认证结果的可见提示。 */
const notice = ref('')

onUnmounted(() => {
  life.abort()
  window.clearTimeout(timer)
  if (activeId)
    cancelToolLogin(props.provider, activeId, new AbortController().signal, props.profileId).catch(
      () => undefined
    )
})

/** 更新公开状态，登录结束时让父级重新检查品牌。
 * @param next CLI 当前状态投影。
 */
function show(next: ToolLogin): void {
  if (life.signal.aborted) return
  flow.value = next
  if (next.state === ToolLoginState.Pending) {
    timer = window.setTimeout(() => void poll(next.id), 700)
    return
  }
  activeId = ''
  if (next.state === ToolLoginState.Confirmed) notice.value = 'CLI 已确认登录'
  if (next.state === ToolLoginState.Cancelled) notice.value = '已取消本机登录等待'
  if (next.state === ToolLoginState.Failed) error.value = '登录未完成，请重新检查 CLI 登录状态'
  emit('check')
}

/** 读取当前任务，网络失败时保留取消和手动复查入口。
 * @param id 受理时的任务 UUID。
 * @returns 本次查询状态已处理。
 */
async function poll(id: string): Promise<void> {
  try {
    const next = await readToolLogin(props.provider, id, life.signal, props.profileId)
    if (activeId === id && !busy.value) show(next)
  } catch (failure) {
    if (!life.signal.aborted && activeId === id)
      error.value = failure instanceof Error ? failure.message : '无法读取登录状态'
  }
}

/** 启动原生登录。CLI 会打开官方页面或返回用户可点击的链接。
 * @returns 登录任务已受理或错误已展示。
 */
async function login(): Promise<void> {
  if (activeId || busy.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  const id = crypto.randomUUID()
  activeId = id
  try {
    show(await startToolLogin(props.provider, id, life.signal, props.profileId))
  } catch (failure) {
    if (!life.signal.aborted) {
      activeId = ''
      error.value = failure instanceof Error ? failure.message : '无法启动 CLI 登录'
    }
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}

/** 原生终端处理手动授权码，Web 可以随后复查登录。
 * @returns 本机工具已启动或错误说明已展示。
 */
async function manualLogin(): Promise<void> {
  if (busy.value || activeId || confirming.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await openClaudeLoginTerminal(life.signal, props.profileId)
    if (!life.signal.aborted)
      notice.value = '请在本机 Claude Code 授权流程中输入授权码，完成后点击检查登录。'
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法打开本机授权终端'
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}

/** 请求 Go 停止当前授权等待，并保留 CLI 已确认的终态。
 * @returns 本机任务状态更新。
 */
async function cancel(): Promise<void> {
  if (!activeId || busy.value) return
  busy.value = true
  error.value = ''
  window.clearTimeout(timer)
  try {
    show(await cancelToolLogin(props.provider, activeId, life.signal, props.profileId))
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法取消登录'
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}

/** 用户确认后退出，只有 Go 复查通过才展示已退出。
 * @returns 退出完成或错误已展示。
 */
async function logout(): Promise<void> {
  if (!confirming.value || activeId || busy.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await logoutTool(props.provider, life.signal, props.profileId)
    if (life.signal.aborted) return
    notice.value = 'CLI 已确认退出'
    confirming.value = false
    emit('check')
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法退出 CLI 登录'
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}
</script>

<template>
  <section class="grid gap-2 rounded-md border p-3" aria-label="CLI 账号管理">
    <div class="flex flex-wrap gap-2">
      <template v-if="flow?.state === ToolLoginState.Pending">
        <Button variant="outline" :disabled="busy" @click="cancel">取消登录</Button>
        <Button v-if="error" variant="outline" :disabled="busy" @click="poll(flow.id)"
          >继续检查</Button
        >
      </template>
      <template v-else>
        <Button variant="outline" :disabled="busy || confirming" @click="login">登录 CLI</Button>
        <Button
          v-if="provider === AiProvider.Claude"
          variant="outline"
          :disabled="busy || confirming"
          @click="manualLogin"
        >
          在系统终端输入授权码
        </Button>
        <Button variant="ghost" :disabled="busy || confirming" @click="confirming = true"
          >退出登录</Button
        >
      </template>
    </div>
    <template v-if="flow?.state === ToolLoginState.Pending">
      <p role="status" class="settings-caption">请在工具的官方授权页面完成登录。</p>
      <a
        v-if="flow.url"
        :href="flow.url"
        target="_blank"
        rel="noopener noreferrer"
        class="text-sm text-primary underline"
        >打开官方授权页面</a
      >
      <p v-if="flow.code" class="settings-caption">设备码 <code>{{ flow.code }}</code></p>
    </template>
    <div v-if="confirming" class="grid gap-2">
      <p class="settings-caption">退出会影响这台电脑上使用此 CLI 共享登录的应用和连接。</p>
      <div class="flex flex-wrap gap-2">
        <Button variant="destructive" :disabled="busy" @click="logout">确认退出登录</Button>
        <Button variant="outline" :disabled="busy" @click="confirming = false">取消退出</Button>
      </div>
    </div>
    <p v-if="notice" role="status" class="settings-caption">{{ notice }}</p>
    <p v-if="error" role="alert" class="settings-caption text-danger">{{ error }}</p>
  </section>
</template>
