<script setup lang="ts">
/** Bot 对话私有等待行。由父级决定何时渲染，并通过具名插槽提供头像。 */

/** 等待行的受控显示状态，无事件或公开方法。 */
defineProps<{
  /** 已请求停止且服务尚未返回终态时，显示停止进度。 */ stopping?: boolean
}>()
</script>

<template>
  <div class="flex min-h-6 items-center gap-1.5 text-muted-foreground" role="status">
    <slot name="avatar" />
    <span v-if="stopping" class="text-xs">正在停止…</span>
    <template v-else>
      <span class="sr-only">正在思考</span>
      <span aria-hidden="true" class="thinking-dots text-xs leading-none">
        <span v-for="dot in 4" :key="dot">。</span>
      </span>
    </template>
  </div>
</template>

<style scoped>
.thinking-dots {
  display: inline-flex;
}

@media (prefers-reduced-motion: no-preference) {
  .thinking-dots > span {
    animation: thinking-dot 1.2s infinite;
  }

  .thinking-dots > span:nth-child(2) {
    animation-delay: 150ms;
  }

  .thinking-dots > span:nth-child(3) {
    animation-delay: 300ms;
  }

  .thinking-dots > span:nth-child(4) {
    animation-delay: 450ms;
  }
}

@keyframes thinking-dot {
  0%,
  64%,
  100% {
    opacity: 0.45;
  }

  28% {
    opacity: 1;
  }
}
</style>
