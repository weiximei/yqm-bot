<script setup lang="ts">
/** 外部 Web 接入私有表单。现行环境与编辑副本隔离，检查时先登记地址。 */
import { ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { testing } from '@/services/testing'
import { TestBrowserLogin, TestLocatorIssue, TestProjectKind } from '@/services/testing-recording'
import {
  TestOutcome,
  TestViewport,
  type TestEnvironment,
  type TestProject,
  type TestResult
} from '@/services/testing-types'
import { newEnvironment, viewportLabel } from '../../presentation'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import ProjectWorkspaceField from './ProjectWorkspaceField.vue'

/** 选定项目、保存状态和真实连接结果。 */
const props = defineProps<{
  /** 既有项目，新建外部项目时为空。 */ project?: TestProject
  /** 保存或连接检查进行中。 */ busy: boolean
  /** 环境 ID 对应探测反馈。 */ results: Record<string, TestResult>
}>()
/** 保存后留在环境检查或进入用例库。 */
const emit = defineEmits<{
  /** 整体项目与当前编辑环境下标，true 表示检查连接。 */ save: [
    project: TestProject,
    index: number,
    check: boolean
  ]
  /** 返回环境列表。 */ back: []
}>()
/** 由标识选择具体环境，保留其他已登记环境。 */
const selected = ref(0)
/** 环境和项目字段的编辑副本。 */
const draft = ref<TestProject>({
  id: '',
  revision: 0,
  name: '',
  description: '',
  kind: TestProjectKind.External,
  environments: []
})
/** 地址对应的可用本机凭据别名。 */
const aliases = ref<string[]>([])
/** 凭据清单读取失败提示。 */
const aliasError = ref('')

/** 创建默认外部 Web 环境。
 * @returns 可编辑环境配置。
 */
function externalEnvironment(): TestEnvironment {
  return { ...newEnvironment(), login: TestBrowserLogin.Manual, viewport: TestViewport.Desktop }
}

watch(
  () => props.project,
  (next) => {
    draft.value = next
      ? {
          ...next,
          kind: TestProjectKind.External,
          environments: next.environments.map((env) => ({
            ...env,
            login: env.login ?? TestBrowserLogin.None,
            viewport: env.viewport ?? TestViewport.Desktop
          }))
        }
      : {
          id: '',
          revision: 0,
          name: '',
          description: '',
          kind: TestProjectKind.External,
          environments: [externalEnvironment()]
        }
    if (!draft.value.environments.length) draft.value.environments.push(externalEnvironment())
    selected.value = Math.min(selected.value, draft.value.environments.length - 1)
  },
  { immediate: true }
)
watch(
  () =>
    [
      draft.value.environments[selected.value]?.login,
      draft.value.environments[selected.value]?.url
    ] as const,
  async ([mode, url], _old, cleanup) => {
    aliases.value = []
    aliasError.value = ''
    if (mode !== TestBrowserLogin.Credential || !url || !URL.canParse(url)) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    try {
      aliases.value = await testing.credentialRefs(url, controller.signal)
    } catch {
      if (!controller.signal.aborted) aliasError.value = '无法读取同源账号引用。'
    }
  },
  { immediate: true }
)

/** 提交所有环境并清理当前模式不使用的凭据引用。
 * @param check true 时先保存再检查选中环境。
 */
function save(check: boolean): void {
  const value = {
    ...draft.value,
    environments: draft.value.environments.map((item) => ({
      ...item,
      credentialRef: item.login === TestBrowserLogin.Credential ? item.credentialRef : undefined
    }))
  }
  emit('save', value, selected.value, check)
}
</script>

<template>
  <section class="testing-section">
    <header class="testing-heading">
      <div>
        <h2>{{ project ? '项目与环境' : '接入 Web 项目' }}</h2>
        <p>{{ draft.name || '新建测试项目' }} · 浏览器接入</p>
      </div>
      <Button size="sm" variant="outline" @click="emit('back')">
        <TestingActionIcon name="back" />返回项目列表
      </Button>
    </header>
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.75fr)_minmax(0,1fr)]">
      <form class="testing-panel testing-dialog-body" @submit.prevent="save(false)">
        <div>
          <h3>测试环境与登录</h3>
          <p class="testing-muted">为录制与试跑绑定测试环境和登录方式。</p>
        </div>
        <label class="testing-field"
          >项目名称<Input v-model="draft.name" required maxlength="100"
        /></label>
        <ProjectWorkspaceField v-model="draft.workspaceId" :busy="busy" />
        <div class="grid gap-1">
          <span class="text-sm">项目类型</span
          ><span class="rounded-md bg-accent p-3 text-sm text-primary"
            >无法修改源码的 Web 项目</span
          >
        </div>
        <div
          v-for="(env, index) in draft.environments"
          :key="env.id || index"
          v-show="selected === index"
          class="grid gap-3"
        >
          <div class="grid gap-3 md:grid-cols-2">
            <label class="testing-field">环境名称<Input v-model="env.name" required /></label>
            <label class="testing-field"
              >测试视口<select v-model="env.viewport" class="testing-select">
                <option v-for="item in TestViewport" :key="item" :value="item">
                  {{ viewportLabel[item] }}
                </option>
              </select></label
            >
          </div>
          <label class="testing-field"
            >测试地址<Input
              v-model="env.url"
              type="url"
              required
              placeholder="https://portal.example.test"
          /></label>
          <label class="testing-field"
            >登录方式<select v-model="env.login" class="testing-select">
              <option :value="TestBrowserLogin.Manual">在浏览器中手动登录</option>
              <option :value="TestBrowserLogin.Credential">使用同源测试账号引用</option>
              <option :value="TestBrowserLogin.None">无需登录</option>
            </select></label
          >
          <label v-if="env.login === TestBrowserLogin.Credential" class="testing-field"
            >测试账号引用<select v-model="env.credentialRef" class="testing-select" required>
              <option :value="undefined" disabled>请选择同源账号</option>
              <option
                v-if="env.credentialRef && !aliases.includes(env.credentialRef)"
                :value="env.credentialRef"
              >
                {{ env.credentialRef }}
              </option>
              <option v-for="alias in aliases" :key="alias">{{ alias }}</option>
            </select></label
          >
          <p v-if="aliasError" role="alert" class="text-sm text-danger">{{ aliasError }}</p>
          <details class="text-sm">
            <summary>部署及业务前置条件</summary>
            <div class="mt-2 grid gap-2">
              <label class="testing-field">部署版本<Input v-model="env.version" /></label>
              <label class="testing-field"
                >版本核对接口<Input v-model="env.versionPath" placeholder="同源路径，例如 /version"
              /></label>
              <label class="testing-field">本轮数据准备<Input v-model="env.conditions" /></label>
            </div>
          </details>
        </div>
        <div class="testing-actions" v-if="draft.environments.length > 1">
          <label class="testing-field"
            >编辑环境<select v-model="selected" class="testing-select">
              <option v-for="(env, index) in draft.environments" :key="index" :value="index">
                {{ env.name || `测试环境 ${index + 1}` }}
              </option>
            </select></label
          >
        </div>
        <div class="flex flex-wrap justify-between gap-2 border-t pt-4">
          <Button
            size="sm"
            variant="ghost"
            :disabled="busy"
            @click="
              draft.environments.push(externalEnvironment());
              selected = draft.environments.length - 1
            "
            ><TestingActionIcon name="add" />添加环境</Button
          >
          <div class="testing-actions">
            <Button
              size="sm"
              variant="outline"
              :disabled="busy || !draft.name || !draft.environments[selected]?.url"
              @click="save(true)"
              ><TestingActionIcon name="checkConnection" />{{
                busy ? '正在检查…' : '检查连接'
              }}</Button
            >
            <Button type="submit" size="sm" :disabled="busy">
              <TestingActionIcon name="save" />保存并进入用例库
            </Button>
          </div>
        </div>
      </form>
      <article class="testing-panel grid gap-3">
        <div>
          <h3>浏览器接入</h3>
          <p class="testing-muted">使用工作台内的浏览器检查连接并完成登录。</p>
        </div>
        <dl class="testing-meta">
          <dt>地址检查</dt>
          <dd
            role="status"
            :class="
              results[draft.environments[selected]?.id ?? '']?.status === TestOutcome.Failed
                ? 'text-danger'
                : 'text-success'
            "
          >
            {{ results[draft.environments[selected]?.id ?? '']?.actual || '待检查' }}
          </dd>
          <dt>登录状态</dt>
          <dd
            :class="
              results[draft.environments[selected]?.id ?? '']?.diagnostic?.issue ===
              TestLocatorIssue.Login
                ? 'text-warning'
                : ''
            "
          >
            {{
              draft.environments[selected]?.login === TestBrowserLogin.None
                ? '无需登录'
                : '进入浏览器后完成'
            }}
          </dd>
          <dt>定位方式</dt>
          <dd>角色、名称、标签、区域文本</dd>
        </dl>
      </article>
    </div>
  </section>
</template>
