<script setup lang="ts">
/** 私有项目与环境弹窗，编辑副本，保存成功由父级关闭。 */
import { ref, watch } from 'vue'
import { Plus, Trash2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { testing } from '@/services/testing'
import type { TestProject } from '@/services/testing-types'
import { newEnvironment } from '../../presentation'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import ProjectWorkspaceField from './ProjectWorkspaceField.vue'

/** 获取当前已保存项目；缺省新建。 */
const props = defineProps<{
  /** 已保存项目，可空。 */ project?: TestProject
  /** 保存中防止重复操作。 */ busy: boolean
  /** 服务反馈，由页面清空。 */ error: string
}>()
/** 提交整个项目草稿。 */
const emit = defineEmits<{ /** 请求持久化。 */ save: [value: TestProject] }>()
/** 控制弹窗是否可见。 */
const open = defineModel<boolean>('open', { required: true })
/** 项目及环境的隔离编辑副本。 */
const draft = ref<TestProject>({
  id: '',
  revision: 0,
  name: '',
  description: '',
  environments: []
})

watch(open, (visible) => {
  if (!visible) return
  draft.value = props.project
    ? {
        ...props.project,
        environments: props.project.environments.map((env) => ({ ...env }))
      }
    : {
        id: '',
        revision: 0,
        name: '',
        description: '',
        environments: [newEnvironment()]
      }
})

/** 各测试地址的别名列表，仅保留有效且成功返回的当前查询。 */
const accounts = ref(new Map<string, string[]>())
/** 当前加载失败的测试地址，其他已加载环境仍可保存。 */
const unavailable = ref(new Set<string>())
/** 已发出查询，成功或失败后恢复选择。 */
const pending = ref(new Set<string>())

/** 判断地址是否可查询账号别名。
 * @param address 表单当前输入。
 * @returns 地址是无内联身份的 HTTP(S) URL。
 */
function validAddress(address: string): boolean {
  if (!URL.canParse(address)) return false
  const value = new URL(address)
  return ['http:', 'https:'].includes(value.protocol) && !value.username && !value.password
}

watch(
  () => (open.value ? draft.value.environments.map(({ url }) => url.trim()) : []),
  async (addresses, _previous, cleanup) => {
    const request = new AbortController()
    cleanup(() => request.abort())
    accounts.value = new Map()
    unavailable.value = new Set()
    const unique = [...new Set(addresses.filter(validAddress))]
    pending.value = new Set(unique)
    for (const address of unique) {
      try {
        const values = await testing.credentialRefs(address, request.signal)
        if (!request.signal.aborted) accounts.value.set(address, values)
      } catch {
        if (!request.signal.aborted) unavailable.value.add(address)
      } finally {
        if (!request.signal.aborted) pending.value.delete(address)
      }
      if (request.signal.aborted) return
    }
  }
)
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[88dvh] max-w-[596px] overflow-y-auto">
      <DialogTitle>{{ project ? '项目与环境设置' : '新建测试项目' }}</DialogTitle>
      <DialogDescription>管理测试项目、环境、账号引用和运行基础条件。</DialogDescription>
      <form class="testing-dialog-body" @submit.prevent="emit('save', draft)">
        <label class="testing-field"
          >项目名称<Input v-model="draft.name" required maxlength="100"
        /></label>
        <label class="testing-field"
          >项目说明<Input v-model="draft.description" maxlength="250"
        /></label>
        <ProjectWorkspaceField v-if="open" v-model="draft.workspaceId" :busy="busy" />
        <fieldset
          v-for="(environment, index) in draft.environments"
          :key="environment.id || index"
          class="testing-dialog-body rounded-lg border p-3"
        >
          <legend class="px-1 text-sm">测试环境 {{ index + 1 }}</legend>
          <div class="grid grid-cols-2 gap-3">
            <label class="testing-field"
              >环境名称<Input v-model="environment.name" required placeholder="QA"
            /></label>
            <label class="testing-field"
              >部署版本<Input v-model="environment.version" placeholder="本轮实测版本"
            /></label>
          </div>
          <label class="testing-field"
            >测试地址<Input
              v-model="environment.url"
              type="url"
              required
              placeholder="https://qa.example.test"
          /></label>
          <label class="testing-field">
            版本核对接口
            <Input v-model="environment.versionPath" placeholder="/version（可使用入口响应头）" />
          </label>
          <label class="testing-field">
            测试账号引用
            <select
              v-model="environment.credentialRef"
              class="testing-select"
              :disabled="pending.has(environment.url.trim())"
            >
              <option :value="undefined">
                {{ pending.has(environment.url.trim()) ? '正在查找测试账号…' : '不使用测试账号' }}
              </option>
              <option
                v-if="
                  environment.credentialRef &&
                  !accounts.get(environment.url.trim())?.includes(environment.credentialRef)
                "
                :value="environment.credentialRef"
              >
                {{ environment.credentialRef }}（当前不可用）
              </option>
              <option
                v-for="alias in accounts.get(environment.url.trim())"
                :key="alias"
                :value="alias"
              >
                {{ alias }}
              </option>
            </select>
          </label>
          <p v-if="unavailable.has(environment.url.trim())" class="text-xs text-danger">
            无法读取本机测试账号清单。
          </p>
          <label v-if="environment.account" class="testing-field"
            >账号说明<Input v-model="environment.account"
          /></label>
          <label class="testing-field"
            >基础条件<Textarea
              v-model="environment.conditions"
              rows="2"
              placeholder="运行前依赖的测试数据或业务角色"
          /></label>
          <Button
            size="sm"
            variant="ghost"
            class="justify-self-end"
            @click="draft.environments.splice(index, 1)"
            ><Trash2 />移除环境</Button
          >
        </fieldset>
        <Button
          size="sm"
          variant="outline"
          class="justify-self-start"
          @click="draft.environments.push(newEnvironment())"
          ><Plus />添加测试环境</Button
        >
        <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
        <footer class="testing-dialog-actions">
          <Button variant="outline" size="sm" :disabled="busy" @click="open = false">
            <TestingActionIcon name="cancel" />取消
          </Button>
          <Button type="submit" size="sm" :disabled="busy"
            ><TestingActionIcon name="save" />{{ busy ? '保存中…' : '保存项目与环境' }}</Button
          >
        </footer>
      </form>
    </DialogContent>
  </Dialog>
</template>
