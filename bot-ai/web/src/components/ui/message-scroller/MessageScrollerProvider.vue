<script setup lang="ts">
/** 公共消息滚动上下文。接收默认位置与跟随偏好，默认插槽内共享滚动引擎。 */
import type { MessageScrollerProviderProps } from './useMessageScroller'
import { provideMessageScroller } from './useMessageScroller'

/** 调用方提供的公开属性。 */
const props = defineProps<MessageScrollerProviderProps>()

provideMessageScroller(props)
</script>

<template>
  <slot />
</template>
