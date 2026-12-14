<script setup lang="ts">
/** Skills 私有导入窗口。只读取用户明确选择的目录，预览结果确认后才写入 Go 管理的本机库。 */
import { computed, onScopeDispose, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { LocalRequestError } from '@/services/local-request'
import {
  SkillSource,
  previewSkill,
  publishSkill,
  skillFileData,
  skillMainFile,
  skillMaxBytes,
  skillMaxFiles,
  type SkillDetail,
  type SkillPackage
} from '@/services/skills'
import SkillDialogFrame from './SkillDialogFrame.vue'
import SkillIcon from './SkillIcon.vue'

/** 由设置页或本窗口关闭操作控制。 */ const open = defineModel<boolean>({ required: true })
/** 发布后通知外层刷新真实列表。 */
const emit = defineEmits<{ /** 已保存的导入结果。 */ saved: [skill: SkillDetail] }>()
/** 浏览器目录选择控件。 */ const picker = useTemplateRef('picker')
/** 待提交的目录及原文件内容。 */ const pack = shallowRef<SkillPackage>()
/** 当前选择已通过 Go 目录验证时存在。 */ const preview = shallowRef<SkillDetail>()
/** 目录浏览器提供的顶层名称，不显示本机绝对路径。 */ const folder = ref('')
/** 用户输入的发布目录名。 */ const id = ref('')
/** 当前错误或本地限制反馈。 */ const error = ref('')
/** 预检会读取本地目录和 Go 验证结果。 */ const reading = ref(false)
/** 确认导入之后锁住重复写入和手动关闭。 */ const saving = ref(false)
/** 目录名无效或同名时显示替代名称。 */ const rename = ref(false)
/** 写入当前页面生命周期。 */ const lifetime = new AbortController()
/** 只允许最新的目录读取更新预览。 */ let pending: AbortController | undefined
/** 展示主文件与一级附带目录，保留任意新增文件夹名称。 */
const groups = computed(() => [
  ...new Set(preview.value?.files.map((file) => file.split('/')[0] ?? file))
])
onScopeDispose(() => {
  lifetime.abort()
  pending?.abort()
})

/** 清理上次读取，保留浏览器能力，重新选择可使用同一文件夹。 */
function reset(): void {
  pending?.abort()
  pending = undefined
  pack.value = preview.value = undefined
  folder.value = id.value = error.value = ''
  reading.value = rename.value = false
}
watch(open, (value) => {
  if (!value && !saving.value) reset()
})

/** 校验当前待发布目录，失败时保留文件以便改名。
 * @param input 浏览器明确选择且已读取的文件。
 * @param signal 当前选择的取消信号。
 * @returns 预览已尝试获取。
 */
async function validate(input: SkillPackage, signal: AbortSignal): Promise<void> {
  const result = await previewSkill(input, signal)
  if (!signal.aborted) {
    preview.value = result
    rename.value = false
  }
}

/** 顺序读取用户选定的文件，限制内存和并发占用。
 * @param event 浏览器文件输入的原生 change 事件。
 * @returns 载荷校验已尝试完成。
 */
async function choose(event: Event): Promise<void> {
  const input = event.currentTarget
  if (!(input instanceof HTMLInputElement)) return
  const files = Array.from(input.files ?? [])
  input.value = ''
  if (!files.length) return
  reset()
  const controller = new AbortController()
  pending = controller
  reading.value = true
  try {
    if (
      files.length > skillMaxFiles ||
      files.reduce((size, file) => size + file.size, 0) > skillMaxBytes
    )
      throw new Error('目录最多包含 128 个文件，合计不能超过 8 MiB。')
    const original = files[0]?.webkitRelativePath.split('/')[0] ?? ''
    if (!original || !files.every((file) => file.webkitRelativePath.startsWith(original + '/')))
      throw new Error('请选择一个完整 Skill 文件夹。')
    if (!files.some((file) => file.webkitRelativePath === original + '/' + skillMainFile))
      throw new Error('选中的目录缺少 SKILL.md，请重新选择完整的 Skill 文件夹。')
    folder.value = original
    id.value = original
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '')
      .slice(0, 64)
      .replace(/-$/, '')
    const upload: SkillPackage = { id: id.value, source: SkillSource.Imported, files: [] }
    for (const file of files) {
      const bytes = new Uint8Array(await file.arrayBuffer())
      if (controller.signal.aborted) return
      upload.files.push({
        path: file.webkitRelativePath.slice(original.length + 1),
        data: skillFileData(bytes)
      })
    }
    pack.value = upload
    if (!id.value) {
      rename.value = true
      return
    }
    await validate(upload, controller.signal)
  } catch (failure) {
    if (!controller.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '目录读取失败'
  } finally {
    if (!controller.signal.aborted) reading.value = false
  }
}

/** 对用户修改的目录名重新验证，或确认保存已预览的目录。
 * @returns 预览或写入已结算。
 */
async function confirm(): Promise<void> {
  if (!pack.value || !id.value.trim() || saving.value || reading.value) return
  error.value = ''
  saving.value = true
  const input = { ...pack.value, id: id.value.trim() }
  try {
    if (!preview.value) {
      await validate(input, lifetime.signal)
      return
    }
    const result = await publishSkill(input, lifetime.signal)
    if (lifetime.signal.aborted) return
    emit('saved', result)
    saving.value = false
    open.value = false
  } catch (failure) {
    if (lifetime.signal.aborted) return
    rename.value = (failure instanceof LocalRequestError && failure.status === 409) || rename.value
    error.value = failure instanceof Error ? failure.message : '导入失败，请重试。'
  } finally {
    if (!lifetime.signal.aborted) saving.value = false
  }
}
</script>

<template>
  <SkillDialogFrame
    v-model="open"
    title="导入 Skill"
    icon="title-import"
    :width="620"
    :height="preview ? 318 : 350"
    :locked="saving"
    :description="
      preview ? '文件夹已读取，确认后保存到本机 Skill 库。' : '选择一个已有的本地 Skill 文件夹。'
    "
  >
    <div class="min-h-0 overflow-auto">
      <input
        ref="picker"
        type="file"
        webkitdirectory
        multiple
        hidden
        aria-label="选择 Skill 文件夹"
        @change="choose"
      />
      <div
        v-if="!preview"
        class="skill-card grid justify-items-center gap-2 bg-background p-3.5 text-center"
      >
        <SkillIcon name="pick-folder" class="text-muted-foreground" />
        <p class="skill-section-title">选择包含 SKILL.md 的文件夹</p>
        <p class="skill-muted">确认导入后，会复制整个目录及附带的脚本、资料与模板。</p>
        <Button :disabled="reading || saving" @click="picker?.click()">
          <SkillIcon name="import" />{{ reading ? '读取中…' : '选择文件夹' }}
        </Button>
      </div>
      <template v-else>
        <div class="skill-split mb-2.5">
          <div class="min-w-0">
            <p class="skill-section-title wrap-anywhere">{{ folder }}</p>
            <p class="skill-muted">{{ preview.files.length }} 个文件</p>
          </div>
          <div class="flex items-center gap-2">
            <span class="skill-badge skill-success">校验通过</span>
            <Button variant="outline" :disabled="reading || saving" @click="picker?.click()"
              ><SkillIcon name="folder" />更换文件夹</Button
            >
          </div>
        </div>
        <div class="skill-card grid gap-1.5 p-3">
          <p class="skill-section-title">{{ preview.name }}</p>
          <p class="skill-muted wrap-anywhere">{{ preview.description }}</p>
          <div class="mt-0.5 flex flex-wrap gap-1.5">
            <span v-for="entry in groups" :key="entry" class="skill-badge text-foreground">
              <SkillIcon
                :name="
                  entry === skillMainFile
                    ? 'import-file'
                    : entry === 'scripts'
                      ? 'import-code'
                      : 'import-folder'
                "
              />{{ entry }}
            </span>
          </div>
        </div>
      </template>
      <label v-if="rename" class="mt-3 grid gap-1 skill-muted">
        修改目录名称
        <Input v-model="id" maxlength="64" placeholder="小写字母、数字和连字符" />
      </label>
      <p v-if="error" role="alert" class="mt-2 text-danger">{{ error }}</p>
    </div>
    <template #footer>
      <span class="skill-muted">{{
        preview ? '平台会使用导入后的目录副本。' : '先校验目录内容，再预览并确认导入。'
      }}</span>
      <div class="flex gap-2">
        <Button variant="ghost" :disabled="saving" @click="open = false"
          ><SkillIcon name="cancel" />取消</Button
        >
        <Button
          v-if="preview || rename"
          :disabled="saving || reading || !id.trim()"
          @click="confirm"
        >
          <SkillIcon name="confirm" />{{ preview ? '确认导入' : '校验目录' }}
        </Button>
      </div>
    </template>
  </SkillDialogFrame>
</template>
