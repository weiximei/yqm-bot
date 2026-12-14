<script setup lang="ts">
/** AI 测试私有导航。项目与当前视图受控，选择通过 emits 交给页面同步 URL。
 * 首页展示项目列表和新增按钮。选择项目后进入包含「项目与环境」的项目导航。
 * 支持内嵌窗口按钮的桌面壳由父级控制侧栏是否折叠，展开按钮保持可聚焦。
 */
import { History, Plus } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import target from '@/assets/testing/target.svg'
import overview from '@/assets/testing/overview.svg'
import monitor from '@/assets/testing/environment.svg'
import file from '@/assets/testing/cases.svg'
import check from '@/assets/testing/suites.svg'
import rotate from '@/assets/testing/automation.svg'
import collapse from '@/assets/bot/collapse.svg'
import add from '@/assets/testing/navigation-add.svg'
import type { TestProject } from '@/services/testing-types'
import flow from '@/assets/testing/library/flow-navigation.svg'
import requirement from '@/assets/testing/requirements/sparkles.svg'
import { TestingView, viewLabel } from '../../presentation'

/** 当前项目及导航显示。 */
const props = defineProps<{
  /** 可访问的测试项目。 */ projects: TestProject[]
  /** 正在查看的项目，可空。 */ projectId: string
  /** 活动视图。 */ view: TestingView
  /** 在工作台顶部放置桌面窗口控件和侧栏按钮。 */ desktopWindowLayout: boolean
  /** 桌面侧栏收起时只呈现展开按钮。 */ collapsed: boolean
  /** 最近一次 Go 快照中各项目的未结束运行数，缺项为零。 */ runningByProject: ReadonlyMap<
    string,
    number
  >
}>()
/** 页面动作，无内部路由写入。 */
const emit = defineEmits<{
  /** 切换内部页面。 */ view: [value: TestingView]
  /** 打开所选项目概览。 */ project: [id: string]
  /** 点击工作台项目栏的新增按钮时打开新建项目。 */ create: []
  /** 切换桌面侧栏是否展开，无载荷。 */ toggle: []
}>()
/** 原稿对应的项目导航及 Figma SVG。 */
const entries = [
  { view: TestingView.Overview, icon: overview },
  { view: TestingView.Task, icon: file },
  { view: TestingView.Requirements, icon: requirement },
  { view: TestingView.Projects, icon: monitor },
  { view: TestingView.Library, icon: file },
  { view: TestingView.Flows, icon: flow },
  { view: TestingView.Suites, icon: check },
  { view: TestingView.Automation, icon: rotate },
  { view: TestingView.History, icon: '' }
]

/** 项目切换仅接受 Go 返回的稳定 ID。
 * @param value Select 提交的受控值。
 */
function select(value: unknown): void {
  if (typeof value === 'string' && props.projects.some(({ id }) => id === value))
    emit('project', value)
}
</script>

<template>
  <aside class="testing-sidebar">
    <div class="testing-sidebar-heading">
      <h1 v-show="!collapsed" class="flex items-center gap-2 text-base font-medium">
        <span
          class="testing-icon"
          :style="{ maskImage: 'url(' + JSON.stringify(target) + ')' }"
        />AI 测试
      </h1>
      <Button
        v-if="desktopWindowLayout"
        variant="ghost"
        size="icon-sm"
        class="testing-sidebar-toggle"
        :aria-label="collapsed ? '展开 AI 测试侧栏' : '收起 AI 测试侧栏'"
        :aria-expanded="!collapsed"
        aria-controls="testing-navigation"
        @click="emit('toggle')"
      >
        <span
          aria-hidden="true"
          class="testing-sidebar-toggle-icon"
          :style="{ maskImage: 'url(' + JSON.stringify(collapse) + ')' }"
        />
      </Button>
    </div>
    <nav
      v-show="!collapsed"
      id="testing-navigation"
      class="testing-sidebar-nav sidebar-scroll scrollbar-visible scrollbar-slim flex min-h-0 flex-col gap-2.5 overflow-auto"
      aria-label="AI 测试导航"
    >
      <Button
        size="sm"
        variant="ghost"
        class="testing-nav-button testing-dashboard-nav-button"
        :aria-current="view === TestingView.Dashboard ? 'page' : undefined"
        @click="emit('view', TestingView.Dashboard)"
      >
        <span
          class="testing-icon"
          :style="{ maskImage: 'url(' + JSON.stringify(overview) + ')' }"
        />{{ desktopWindowLayout ? '总览' : 'AI 测试工作台' }}
      </Button>
      <template v-if="view === TestingView.Dashboard">
        <div v-if="desktopWindowLayout" class="testing-sidebar-divider" aria-hidden="true" />
        <div
          class="testing-project-list-heading flex items-center justify-between border-t pt-2 text-xs text-muted-foreground"
        >
          测试项目
          <Button size="icon-xs" variant="ghost" aria-label="新建测试项目" @click="emit('create')">
            <span
              v-if="desktopWindowLayout"
              aria-hidden="true"
              class="testing-icon"
              :style="{ maskImage: 'url(' + JSON.stringify(add) + ')' }"
            />
            <Plus v-else />
          </Button>
        </div>
        <Button
          v-for="project in projects"
          :key="project.id"
          size="sm"
          variant="ghost"
          class="testing-nav-button"
          @click="emit('project', project.id)"
        >
          <span class="testing-monogram" aria-hidden="true">{{
            project.name.slice(0, 1).toUpperCase()
          }}</span
          ><span class="truncate">{{ project.name }}</span>
          <span
            v-if="desktopWindowLayout && runningByProject.get(project.id)"
            class="testing-project-run-count"
          >
            {{ runningByProject.get(project.id) }} 项运行
          </span>
        </Button>
      </template>
      <template v-else>
        <Select
          v-if="projects.length"
          :model-value="projectId || undefined"
          @update:model-value="select"
        >
          <SelectTrigger class="w-full" aria-label="切换测试项目"
            ><SelectValue placeholder="选择测试项目"
          /></SelectTrigger>
          <SelectContent
            ><SelectItem v-for="project in projects" :key="project.id" :value="project.id">{{
              project.name
            }}</SelectItem></SelectContent
          >
        </Select>
        <p
          v-else
          class="flex min-h-9 items-center px-2 text-sm whitespace-nowrap text-muted-foreground"
        >
          暂无测试项目
        </p>
        <div v-if="projectId" class="border-t" />
        <Button
          v-for="entry in projectId ? entries : []"
          :key="entry.view"
          size="sm"
          variant="ghost"
          class="testing-nav-button"
          :aria-current="
            view === entry.view ||
            (entry.view === TestingView.History && view === TestingView.Report)
              ? 'page'
              : undefined
          "
          @click="emit('view', entry.view)"
        >
          <span
            v-if="entry.icon"
            class="testing-icon"
            :class="{ 'testing-flow-icon': entry.view === TestingView.Flows }"
            :style="{ maskImage: 'url(' + JSON.stringify(entry.icon) + ')' }"
          /><History v-else />
          {{ viewLabel[entry.view] }}
        </Button>
      </template>
    </nav>
  </aside>
</template>
