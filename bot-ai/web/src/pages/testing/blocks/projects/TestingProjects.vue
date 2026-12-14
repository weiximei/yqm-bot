<script setup lang="ts">
/** 私有项目列表和环境配置区。有 project 时仅显示该项目的环境，连接结果来自真实浏览器探测。 */
import { Settings } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import type { TestProject, TestResult } from '@/services/testing-types'
import { TestProjectKind } from '@/services/testing-recording'
import RunState from '../runs/RunState.vue'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
/** 页面传入的项目与检测反馈。 */
defineProps<{
  /** 用户创建的项目。 */ projects: TestProject[]
  /** 配置环境的项目；省略时显示全局项目列表和新建入口。 */ project?: TestProject
  /** 按环境 ID 保存的检测。 */ results: Record<string, TestResult>
  /** 检测中的环境 ID，空时无请求。 */ checking: string
}>()
/** 项目、配置或启动连接检查。 */
const emit = defineEmits<{
  /** 创建项目。 */ create: []
  /** 使用浏览器接入外部项目。 */ external: []
  /** 编辑当前配置。 */ configure: []
  /** 切换项目。 */ project: [id: string]
  /** 连接检查。 */ check: [id: string]
}>()
</script>
<template>
  <section class="testing-section">
    <header class="testing-heading">
      <div>
        <h2>{{ project ? '项目与环境' : '管理项目' }}</h2>
        <p v-if="project">配置 {{ project.name }} 的测试环境、账号引用和连接检查。</p>
      </div>
      <div v-if="!project" class="testing-actions">
        <Button size="sm" variant="outline" @click="emit('external')"
          >接入无法修改源码的 Web 项目</Button
        >
        <Button size="sm" @click="emit('create')"
          ><TestingActionIcon name="add" />新建测试项目</Button
        >
      </div>
    </header>
    <article v-if="!project" class="testing-panel">
      <div class="testing-panel-heading"><h3>测试项目</h3></div>
      <p v-if="!projects.length" class="testing-empty">
        还没有测试项目。请选择自研 Web 或浏览器接入。
      </p>
      <div v-for="item in projects" :key="item.id" class="testing-panel-row">
        <div class="flex min-w-0 items-center gap-2">
          <span class="testing-monogram">{{ item.name.slice(0, 1) }}</span>
          <div class="min-w-0">
            <strong>{{ item.name }}</strong>
            <p class="testing-muted">
              {{
                item.description ||
                (item.kind === TestProjectKind.External ? '浏览器接入' : '自研 Web')
              }}
              · {{ item.environments.length }} 个环境
            </p>
          </div>
        </div>
        <Button size="sm" variant="outline" @click="emit('project', item.id)"
          ><TestingActionIcon name="open" />打开 {{ item.name }}</Button
        >
      </div>
    </article>
    <article v-else class="testing-panel">
      <div class="testing-panel-heading">
        <h3>环境配置</h3>
        <Button size="sm" variant="outline" @click="emit('configure')"
          ><Settings />配置运行环境</Button
        >
      </div>
      <dl class="testing-meta">
        <dt>项目</dt>
        <dd>{{ project.name }}</dd>
        <dt>测试地址</dt>
        <dd>{{ project.environments[0]?.url ?? '未配置' }}</dd>
        <dt>账号引用</dt>
        <dd>
          {{
            project.environments[0]?.credentialRef || project.environments[0]?.account || '未登记'
          }}
        </dd>
        <dt>本轮数据准备</dt>
        <dd>{{ project.environments[0]?.conditions || '未登记' }}</dd>
      </dl>
      <div v-for="env in project.environments" :key="env.id" class="testing-panel-row border-t">
        <div>
          <strong>{{ env.name }}</strong>
          <p class="testing-muted">{{ env.version || '未标记部署版本' }} · {{ env.url }}</p>
        </div>
        <div class="testing-actions">
          <RunState
            v-if="results[env.id]"
            :status="results[env.id]?.status"
            :title="results[env.id]?.actual"
          />
          <Button size="sm" variant="outline" :disabled="!!checking" @click="emit('check', env.id)"
            ><TestingActionIcon name="rerun" />{{
              checking === env.id ? '正在检查…' : '检查 ' + env.name
            }}</Button
          >
        </div>
      </div>
    </article>
    <p v-if="project" class="rounded-lg border bg-secondary p-4 text-muted-foreground">
      账号通过引用获取。测试环境和基础条件保存在当前项目内。
    </p>
  </section>
</template>
