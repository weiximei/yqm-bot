<script setup lang="ts">
/** 私有环节选择弹窗。成员引用同项目资产的当前定义，绑定按行解析。 */
import { computed, onScopeDispose, ref, watch } from 'vue'
import { testing } from '@/services/testing'
import { Button } from '@/components/ui/button'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import {
  AssetKind,
  type TestAsset,
  type TestMember,
  type TestFlowMemberInspection,
  type TestScriptChoice
} from '@/services/testing-types'
import { assetLabel, currentDefinition, readBindings } from '../../presentation'

/** 同项目资产和编辑目标。 */
const props = defineProps<{
  /** 流程或套件的类型。 */ kind: AssetKind
  /** 套件的项目归属。 */ projectId: string
  /** 同项目资产。 */ assets: TestAsset[]
  /** 既有环节，空时新建。 */ member?: TestMember
  /** 当前草稿中可用于绑定的前序输出。 */ upstream: string[]
}>()
/** 环节保存后替换或添加。 */
const emit = defineEmits<{
  /** 已选资产和绑定。 */ save: [value: TestMember]
  /** 已提交登记的脚本资产。 */ registered: [asset: TestAsset]
}>()
/** 弹窗开关。 */
const open = defineModel<boolean>('open', { required: true })
/** 候选用例或流程，必须存在当前定义。 */
const candidates = computed(() =>
  props.assets.filter(
    (value) =>
      currentDefinition(value) &&
      (value.kind === AssetKind.Case ||
        (props.kind === AssetKind.Suite &&
          (value.kind === AssetKind.Flow || value.kind === AssetKind.Playwright)))
  )
)
/** 当前选中的引用资产。 */
const id = ref('')
/** 参数绑定文本，每行 name=value。 */
const bindings = ref('')
/** 绑定校验提示。 */
const error = ref('')
/** 本机登记的可复用脚本列表。 */
const scripts = ref<TestScriptChoice[]>([])
/** 本次新建脚本资产使用的脚本 ID。 */
const selectedScript = ref('')
/** 受控成员种类，默认从已保存资产选择。 */
const memberKind = ref(AssetKind.Case)
/** 所选脚本的关联模块与依赖。 */
const moduleName = ref('')
/** 用于 CI 自动筛选的共享依赖，以逗号分隔。 */
const scriptDependencies = ref('')
/** 脚本资产写入状态。 */
const saving = ref(false)
/** 弹窗卸载撤销列表或保存请求。 */
const life = new AbortController()
onScopeDispose(() => life.abort())

/** 仅在选择受信脚本时请求本机清单。
 * @returns 列表加载完毕，错误在弹窗中展示。
 */
async function openScripts(): Promise<void> {
  memberKind.value = AssetKind.Playwright
  error.value = ''
  try {
    const items = await testing.scripts(life.signal)
    if (!life.signal.aborted && open.value) scripts.value = items
  } catch (reason) {
    if (!life.signal.aborted && open.value)
      error.value = reason instanceof Error ? reason.message : '读取脚本清单失败。'
  }
}

/** 将用户选中的脚本登记为当前资产后加入套件，脚本内容仍按指纹校验。
 * @returns 创建或复用后的套件成员。
 * @throws 未选有效脚本或者 Server 拒绝登记时抛错。
 */
async function registerScript(): Promise<TestMember> {
  const ref = scripts.value.find((item) => item.id === selectedScript.value)
  if (!ref) throw new Error('请选择一个已登记的 Playwright 脚本。')
  const existing = props.assets.find((item) => {
    const script = currentDefinition(item)?.script
    return (
      item.kind === AssetKind.Playwright &&
      script?.id === ref.id &&
      script.revision === ref.revision
    )
  })
  const asset =
    existing ??
    (await testing.saveCurrentAsset(
      {
        id: '',
        projectId: props.projectId,
        revision: 0,
        kind: AssetKind.Playwright,
        versions: [],
        draft: {
          name: ref.name,
          goal: '',
          module: moduleName.value,
          dependencies: scriptDependencies.value
            .split(/[,，]/)
            .map((item) => item.trim())
            .filter(Boolean),
          script: { id: ref.id, revision: ref.revision },
          steps: [],
          members: []
        }
      },
      life.signal
    ))
  if (!existing && !life.signal.aborted) emit('registered', asset)
  return { id: asset.id, version: 0, bindings: {} }
}

/** 当前选择的资产。 */
const current = computed(() => candidates.value.find((item) => item.id === id.value))
/** 所选当前定义的输入与输出契约。 */
const variables = ref<TestFlowMemberInspection>()
watch(
  () => [open.value, current.value] as const,
  async ([visible, asset], _previous, cleanup) => {
    variables.value = undefined
    if (!visible || props.kind !== AssetKind.Flow || !asset) return
    const request = new AbortController()
    cleanup(() => request.abort())
    try {
      const result = await testing.inspectFlow(
        props.projectId,
        [{ id: asset.id, version: 0, bindings: {} }],
        request.signal
      )
      if (!request.signal.aborted) variables.value = result.members[0]
    } catch (reason) {
      if (!request.signal.aborted)
        error.value = reason instanceof Error ? reason.message : '无法读取用例参数。'
    }
  }
)
watch(open, (visible) => {
  if (!visible) return
  id.value = props.member?.id ?? ''
  bindings.value = Object.entries(props.member?.bindings ?? {})
    .map(([name, value]) => name + '=' + value)
    .join('\n')
  error.value = ''
  scripts.value = []
  memberKind.value = AssetKind.Case
  selectedScript.value = ''
  moduleName.value = ''
  scriptDependencies.value = ''
})

/** 将人员选中的前序输出设置为本环节的参数。
 * @param name 本环节参数名。
 * @param event 原生选择事件。
 */
function bindOutput(name: string, event: Event): void {
  const field = event.target
  if (!(field instanceof HTMLSelectElement) || !field.value) return
  try {
    const values = readBindings(bindings.value)
    values[name] = '{{' + field.value + '}}'
    bindings.value = Object.entries(values)
      .map(([key, value]) => key + '=' + value)
      .join('\n')
    error.value = ''
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : '无法更新绑定。'
  }
}

/** 校验当前输入，错误保留编辑副本。
 * @returns 成功时发出成员更新，失败时显示校验信息。
 */
async function submit(): Promise<void> {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    if (memberKind.value === AssetKind.Playwright) {
      const member = await registerScript()
      if (life.signal.aborted || !open.value) return
      emit('save', member)
      open.value = false
      return
    }
    if (!current.value) throw new Error('请先选择已保存的资产。')
    emit('save', {
      id: id.value,
      version: 0,
      purpose: props.member?.purpose,
      bindings: current.value?.kind === AssetKind.Playwright ? {} : readBindings(bindings.value)
    })
    open.value = false
  } catch (reason) {
    if (!life.signal.aborted)
      error.value = reason instanceof Error ? reason.message : '检查参数绑定失败。'
  } finally {
    if (!life.signal.aborted) saving.value = false
  }
}
</script>
<template>
  <Dialog :open="open" @update:open="!saving && (open = $event)">
    <DialogContent class="max-w-[512px]">
      <DialogTitle>环节与套件成员</DialogTitle>
      <DialogDescription
        >成员跟随所选资产的当前脚本。流程可以使用前序环节输出，套件成员独立运行。</DialogDescription
      >
      <form class="testing-dialog-body" @submit.prevent="submit">
        <div v-if="kind === AssetKind.Suite && !member" class="testing-actions">
          <Button
            type="button"
            size="sm"
            :variant="memberKind === AssetKind.Case ? 'default' : 'outline'"
            @click="memberKind = AssetKind.Case"
            >已保存资产</Button
          >
          <Button
            type="button"
            size="sm"
            :variant="memberKind === AssetKind.Playwright ? 'default' : 'outline'"
            @click="openScripts"
            >Playwright 脚本</Button
          >
        </div>
        <template v-if="memberKind === AssetKind.Playwright">
          <label class="testing-field"
            >已登记脚本
            <select v-model="selectedScript" class="testing-select" required>
              <option value="" disabled>选择脚本</option>
              <option v-for="item in scripts" :key="item.id" :value="item.id">
                {{ item.name }}
              </option>
            </select>
          </label>
          <label class="testing-field">模块<Input v-model="moduleName" /></label>
          <label class="testing-field"
            >共享依赖<Input v-model="scriptDependencies" placeholder="用逗号分隔"
          /></label>
          <p v-if="!scripts.length && !error" class="testing-muted">
            本机测试清单中还没有可用脚本。
          </p>
        </template>
        <template v-else>
          <label class="testing-field"
            >引用资产<select v-model="id" class="testing-select" required>
              <option value="" disabled>选择引用资产</option>
              <option v-for="item in candidates" :key="item.id" :value="item.id">
                {{ assetLabel[item.kind] }} · {{ currentDefinition(item)?.name }}
              </option>
            </select></label
          >
          <label v-if="current?.kind !== AssetKind.Playwright" class="testing-field"
            >参数绑定<Textarea
              v-model="bindings"
              rows="4"
              placeholder="每行 name=value，可引用 {{前序输出}}"
          /></label>
          <template v-if="variables">
            <label
              v-for="name in upstream.length ? variables.inputs : []"
              :key="name"
              class="testing-field"
            >
              绑定输入 {{ name
              }}<select class="testing-select" @change="bindOutput(name, $event)">
                <option value="">选择前序输出</option>
                <option v-for="output in upstream" :key="output" :value="output">
                  前序输出 · {{ output }}
                </option>
              </select>
            </label>
            <p v-if="variables.inputs.length" class="testing-muted">
              本环节输入 · {{ variables.inputs.join('、') }}
            </p>
            <p v-if="variables.outputs.length" class="testing-muted">
              供后续环节使用 · {{ variables.outputs.join('、') }}
            </p>
          </template>
        </template>
        <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
        <footer class="testing-dialog-actions">
          <Button size="sm" variant="outline" :disabled="saving" @click="open = false"
            ><TestingActionIcon name="cancel" />取消</Button
          ><Button
            size="sm"
            type="submit"
            :disabled="
              saving || (memberKind === AssetKind.Playwright ? !selectedScript : !candidates.length)
            "
            ><TestingActionIcon name="save" />保存环节</Button
          >
        </footer>
      </form>
    </DialogContent>
  </Dialog>
</template>
