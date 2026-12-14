<script setup lang="ts">
/** AI 生成私有等待区块。显示真实等待时间，收起仅隐藏同一轮生成。 */
import { onMounted, onUnmounted, ref } from 'vue'
import { ChevronDown } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import DraftTimeline from './DraftTimeline.vue'
import { DraftStatus, type DraftGeneration } from './draft-generation'

defineProps<{
  /** 本轮提交时间与已提交选项。 */ generation: DraftGeneration
  /** 已提交页面的环境名，空值表示未选择。 */ environment: string
  /** 当前项目已关联源码时，展示本轮参考选择。 */ hasSource: boolean
  /** 正在向 Go 确认连接中断后的任务状态。 */ checking: boolean
}>()
const emit = defineEmits<{
  /** 收起进度，保留工作台内的请求及输入。 */ hide: []
  /** 向页面请求核对本机生成状态。 */ check: []
}>()

/** 客户端显示时钟，隐藏面板或切页后释放。 */
const now = ref(Date.now())
/** 仅在可见状态区块挂载时维护一个秒级计时器。 */
let timer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  timer = setInterval(() => {
    now.value = Date.now()
  }, 1000)
})
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <div class="grid gap-3 text-xs">
    <p class="testing-muted wrap-anywhere">{{ generation.options.goal }}</p>
    <div class="grid gap-1 rounded-md border bg-secondary p-3" role="status">
      <p class="flex items-center gap-2 text-info">
        <TestingActionIcon name="design-progress-clock" />
        {{ generation.status === DraftStatus.Waiting ? '正在等待生成结果' : '正在确认生成状态' }}
      </p>
      <p class="pl-6">
        {{
          generation.status === DraftStatus.Waiting
            ? '草稿保存后可在这里打开。'
            : generation.status === DraftStatus.Unconfirmed
              ? generation.message
              : ''
        }}
      </p>
    </div>
    <DraftTimeline v-if="generation.job" :job="generation.job" />
    <p class="testing-muted border-t pt-3">
      已等待 {{ Math.max(0, Math.floor((now - generation.started) / 1000)) }} 秒
    </p>
    <details class="text-muted-foreground">
      <summary class="cursor-pointer list-none">
        <ChevronDown class="mr-1 inline size-3" aria-hidden="true" />查看已提交的目标与参考选项
      </summary>
      <dl class="mt-2 grid gap-2 rounded-md border bg-background p-2">
        <div>
          <dt>测试目标</dt>
          <dd class="whitespace-pre-wrap wrap-anywhere text-foreground">
            {{ generation.options.goal }}
          </dd>
        </div>
        <div v-if="hasSource">
          <dt>关联源码</dt>
          <dd>{{ generation.options.skipSource ? '已跳过' : '已选用' }}</dd>
        </div>
        <div>
          <dt>关联已有用例</dt>
          <dd>{{ generation.options.useExisting === false ? '已关闭' : '已开启' }}</dd>
        </div>
        <div>
          <dt>夹具参考环境</dt>
          <dd>{{ environment || '通用夹具' }}</dd>
        </div>
        <div>
          <dt>页面定位参考</dt>
          <dd class="wrap-anywhere">
            {{
              generation.options.page
                ? [environment, generation.options.page.path].filter(Boolean).join(' · ')
                : '未选用'
            }}
          </dd>
        </div>
      </dl>
    </details>
    <footer class="testing-dialog-actions">
      <Button type="button" size="sm" variant="outline" @click="emit('hide')">
        <TestingActionIcon name="cancel" />收起
      </Button>
      <Button
        v-if="generation.status === DraftStatus.Unconfirmed"
        type="button"
        size="sm"
        :disabled="checking"
        @click="emit('check')"
      >
        {{ checking ? '正在读取状态…' : '确认生成状态' }}
      </Button>
    </footer>
  </div>
</template>
