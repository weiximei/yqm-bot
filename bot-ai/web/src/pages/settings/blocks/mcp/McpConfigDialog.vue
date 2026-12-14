<script setup lang="ts">
/** MCP 私有连接配置弹窗。启动状态从草稿复制，确认才发出配置。关闭后释放输入的秘密。 */
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { SettingsActionIcon } from '@/pages/settings/types'
import { McpTransport, type McpDraft } from '@/services/mcp-servers'
import { McpCatalogAuth, McpEditorMode, transportLabels, type McpCatalogEntry } from './catalog'
import McpIcon from './McpIcon.vue'
import McpDesktopSetup from './McpDesktopSetup.vue'

/** 一条暂存的认证头或环境变量。 */
interface SecretRow {
  /** 仅用于渲染的稳定行号。 */ id: number
  /** 认证头或环境变量名。 */ name: string
  /** 待保存的新值，未填写时为空。 */ value: string
}

const props = defineProps<{
  /** 当前打开场景。 */ mode: McpEditorMode
  /** 单次打开的初始配置。 */ initial: McpDraft
  /** 已保存凭据的键名，手动输入只会写新值。 */ stored?: string[]
  /** 所选的内置条目。 */ entry?: McpCatalogEntry
  /** 父级正在保存。 */ busy: boolean
  /** 请求失败文案，保留本地输入。 */ error: string
}>()
const emit = defineEmits<{
  /** 关闭并释放草稿。 */ cancel: []
  /** 提交连接或预览草稿。 */ submit: [draft: McpDraft, enabled?: boolean]
  /** 关闭后还原发起弹窗的按钮焦点。 */ restoreFocus: [event: Event]
}>()

/** 可编辑的公开字段初值。 */
const draft = ref({ ...props.initial })
/** 多行参数，每一行是完整实参。 */
const args = ref(props.initial.args?.join('\n') ?? '')
/** 下次新增凭据的局部 ID。 */
let secretId = 0
/** 新填写的凭据，已有配置只显示已保存键名。 */
const secrets = ref<SecretRow[]>(
  Object.entries(props.initial.secrets ?? {}).map(([name, value]) => ({
    id: ++secretId,
    name,
    value
  }))
)
/** 是否明确清除已经保存的全部凭据。 */
const clear = ref(false)
/** 是否编辑 HTTP 连接。 */
const http = computed(() => draft.value.transport === McpTransport.Http)
/** 当前目录条目是否可用工作台已有的方式保存。 */
const canSaveCatalog = computed(() => !!props.entry && props.entry.auth !== McpCatalogAuth.OAuth)
/** 当前只能查看目录连接说明，可选中和复制地址。 */
const previewOnly = computed(() => props.mode === McpEditorMode.Catalog && !canSaveCatalog.value)
/** 草稿仍使用桌面应用提供的官方 HTTP 地址时，展示相应的应用端设置指引。 */
const desktopPreset = computed(
  () =>
    props.entry?.auth === McpCatalogAuth.Desktop &&
    http.value &&
    draft.value.url?.trim() === props.entry.url
)
/** 是否可提交到本机设置。 */
const valid = computed(
  () =>
    !!draft.value.name.trim() &&
    !!(http.value ? draft.value.url?.trim() : draft.value.command?.trim())
)
/** 弹窗主要标题。 */
const title = computed(() => {
  if (props.mode === McpEditorMode.Catalog)
    return `${previewOnly.value ? '预览' : '确认添加'} ${props.initial.name}`
  return props.mode === McpEditorMode.Import ? `编辑 ${props.initial.name}` : '编辑连接配置'
})

/** 添加一条空凭据输入，当远程无凭据时提供常见头名称。 */
function addSecret() {
  clear.value = false
  secrets.value.push({
    id: ++secretId,
    name: http.value && !secrets.value.length ? 'Authorization' : '',
    value: ''
  })
}

/** 清除待保存凭据，最终保存时才更新 SQLite。 */
function clearSecrets() {
  secrets.value = []
  clear.value = true
}

/** 切换协议时清除不适用的凭据，普通输入留在其对应场景。
 * @param value Select 发出的传输值。
 */
function selectTransport(value: unknown) {
  if (value !== McpTransport.Http && value !== McpTransport.Stdio) return
  if (value !== draft.value.transport) clearSecrets()
  draft.value.transport = value
}

/** 返回与传输匹配的配置，避免写回旧连接的凭据。
 * @param enabled 添加时所选的启停状态，编辑时省略。
 */
function submit(enabled?: boolean) {
  if (!valid.value || props.busy || (props.mode === McpEditorMode.Catalog && !canSaveCatalog.value))
    return
  const configured = secrets.value.filter(({ name, value }) => !!name.trim() && value !== '')
  emit(
    'submit',
    {
      ...draft.value,
      name: draft.value.name.trim(),
      url: http.value ? draft.value.url?.trim() : undefined,
      command: http.value ? undefined : draft.value.command?.trim(),
      args: http.value ? undefined : args.value ? args.value.split('\n') : [],
      secrets: desktopPreset.value
        ? undefined
        : clear.value
          ? {}
          : configured.length
            ? Object.fromEntries(configured.map(({ name, value }) => [name.trim(), value]))
            : undefined
    },
    enabled
  )
}
</script>

<template>
  <Dialog :open="true" @update:open="!$event && !busy && emit('cancel')">
    <DialogContent
      class="mcp-modal"
      :show-close-button="false"
      @close-auto-focus="emit('restoreFocus', $event)"
    >
      <div class="mcp-modal-heading">
        <McpIcon
          :name="mode === McpEditorMode.Catalog ? 'panelLink' : http ? 'panelSettings' : 'terminal'"
        />
        <div>
          <DialogTitle>{{ title }}</DialogTitle>
          <DialogDescription>{{
            mode === McpEditorMode.Catalog
              ? '来自内置精选目录 · 服务商连接配置'
              : mode === McpEditorMode.Import
                ? '粘贴导入草稿'
                : '连接变更后需要重新检查。'
          }}</DialogDescription>
        </div>
      </div>
      <form
        class="grid gap-3"
        @submit.prevent="submit(mode === McpEditorMode.Catalog ? true : undefined)"
      >
        <div class="mcp-scope-grid">
          <label class="mcp-field"
            ><span>服务器名称 <span class="text-danger">*</span></span
            ><Input v-model="draft.name" :readonly="previewOnly" required maxlength="80"
          /></label>
          <div class="mcp-field">
            <label for="mcp-transport">连接方式</label>
            <Select
              :model-value="draft.transport"
              :disabled="previewOnly"
              @update:model-value="selectTransport"
            >
              <SelectTrigger id="mcp-transport" class="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem :value="McpTransport.Http">{{
                  transportLabels[McpTransport.Http]
                }}</SelectItem>
                <SelectItem :value="McpTransport.Stdio">{{
                  transportLabels[McpTransport.Stdio]
                }}</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>
        <label v-if="http" class="mcp-field">
          <span>服务器 URL <span class="text-danger">*</span></span
          ><Input
            v-model="draft.url"
            type="url"
            :readonly="previewOnly"
            required
            maxlength="2048"
          />
        </label>
        <template v-else>
          <label class="mcp-field"
            ><span>本地启动程序 <span class="text-danger">*</span></span
            ><Input v-model="draft.command" required maxlength="1024"
          /></label>
          <label class="mcp-field"
            ><span>启动参数</span><Textarea v-model="args" rows="2" placeholder="每行一项"
          /></label>
        </template>
        <section v-if="entry?.auth === McpCatalogAuth.OAuth" class="mcp-modal-card grid gap-2">
          <div class="flex items-center gap-2">
            <McpIcon name="login" />
            <h3>需要 OAuth 登录</h3>
          </div>
          <p class="settings-caption">
            {{ entry.oauthNotice ?? '此服务需要浏览器 OAuth。当前可查看官方配置说明。' }}
          </p>
          <a
            class="text-primary underline underline-offset-2"
            :href="entry.docs"
            target="_blank"
            rel="noopener noreferrer"
            >查看 {{ entry.name }} 连接文档</a
          >
        </section>
        <McpDesktopSetup v-else-if="desktopPreset && entry" :entry="entry" class="mcp-modal-card" />
        <section v-else class="mcp-modal-card grid gap-2">
          <div class="mcp-split">
            <div>
              <h3>{{ http ? '认证设置' : '环境变量' }}</h3>
              <p class="settings-caption">
                {{
                  http ? '支持手动认证头。凭据由本机服务加密保存。' : '变量只传给当前 MCP 程序。'
                }}
              </p>
            </div>
            <Button
              type="button"
              variant="outline"
              :disabled="secrets.length >= 20"
              @click="addSecret"
            >
              <SettingsIcon :name="SettingsActionIcon.Plus" :size="16" />{{
                http ? '添加认证头' : '添加变量'
              }}
            </Button>
          </div>
          <p v-if="clear" class="settings-caption">保存时将清除已有凭据。</p>
          <p v-else-if="stored?.length && !secrets.length" class="settings-caption break-all">
            已保存 {{ stored.join('、') }}。留空沿用，填写会替换整组凭据。
          </p>
          <div v-for="(secret, index) in secrets" :key="secret.id" class="mcp-secret-row">
            <label class="mcp-field"
              ><span>{{ http ? '请求头名称' : '变量名' }}</span
              ><Input v-model="secret.name" maxlength="128"
            /></label>
            <label class="mcp-field"
              ><span>凭据值</span
              ><Input
                v-model="secret.value"
                type="password"
                autocomplete="off"
                maxlength="8192"
                :placeholder="http ? 'Bearer …' : '输入凭据值'"
            /></label>
            <Button
              type="button"
              variant="ghost"
              :aria-label="`移除凭据行 ${index + 1}`"
              @click="secrets.splice(index, 1)"
              ><McpIcon name="trash"
            /></Button>
          </div>
        </section>
        <a
          v-if="entry && canSaveCatalog && !desktopPreset"
          class="w-fit text-primary underline underline-offset-2"
          :href="entry.docs"
          target="_blank"
          rel="noopener noreferrer"
          >查看 {{ entry.name }} 官方配置文档</a
        >
        <section
          v-if="mode === McpEditorMode.Catalog && canSaveCatalog"
          class="mcp-modal-card grid gap-1"
        >
          <h3>默认使用范围</h3>
          <p class="settings-caption">AI 连接 · 当前及以后新增的工作空间</p>
          <p class="settings-caption">保存后可在服务器详情调整。</p>
        </section>
        <p v-if="!http" class="settings-caption">本地命令会在主动检查连接时运行。</p>
        <p v-if="error" class="text-danger" role="alert">{{ error }}</p>
        <div class="mcp-modal-actions">
          <Button type="button" variant="ghost" :disabled="busy" @click="emit('cancel')"
            ><SettingsIcon :name="SettingsActionIcon.Cancel" :size="16" />取消</Button
          >
          <template v-if="mode === McpEditorMode.Catalog && canSaveCatalog">
            <Button
              type="button"
              variant="outline"
              :disabled="busy || !valid"
              @click="submit(false)"
              ><SettingsIcon :name="SettingsActionIcon.Save" :size="16" />仅保存</Button
            >
            <Button type="submit" :disabled="busy || !valid"
              ><SettingsIcon :name="SettingsActionIcon.Check" :size="16" />保存并启用</Button
            >
          </template>
          <template v-else-if="mode !== McpEditorMode.Catalog">
            <Button
              v-if="stored?.length"
              type="button"
              variant="outline"
              class="mcp-danger"
              :disabled="busy || clear"
              @click="clearSecrets"
              ><McpIcon name="trash" />清除凭据</Button
            >
            <Button type="submit" :disabled="busy || !valid"
              ><SettingsIcon :name="SettingsActionIcon.Save" :size="16" />{{
                mode === McpEditorMode.Import ? '保留草稿' : '保存配置'
              }}</Button
            >
          </template>
        </div>
      </form>
    </DialogContent>
  </Dialog>
</template>
