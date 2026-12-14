<script setup lang="ts">
/** 公共主题设置内容区：共享 useTheme 状态，主题色与亮暗独立，读写失败真实反馈。无 Props、事件、业务插槽或公开方法。 */
import { Button } from '@/components/ui/button'
import { ColorMode, useTheme } from '@/composables/useTheme'

/** 主题注册表、当前选项及持久化结果，由共享主题模块统一维护。 */
const {
  themes,
  colorModes,
  currentTheme,
  currentLabel,
  colorMode,
  resolvedMode,
  storageError,
  setTheme,
  setColorMode,
  resetTheme
} = useTheme()
</script>

<template>
  <div class="grid gap-4">
    <fieldset class="space-y-3">
      <legend class="text-sm font-medium">亮暗模式</legend>
      <div class="flex flex-wrap gap-2">
        <Button
          v-for="mode in colorModes"
          :key="mode.id"
          :variant="colorMode === mode.id ? 'default' : 'outline'"
          :aria-pressed="colorMode === mode.id"
          @click="setColorMode(mode.id)"
          >{{ mode.label }}</Button
        >
      </div>
      <p
        v-if="colorMode === ColorMode.System"
        class="text-xs text-muted-foreground"
        aria-live="polite"
      >
        当前系统外观：{{ resolvedMode === ColorMode.Dark ? '暗色' : '亮色' }}
      </p>
    </fieldset>
    <fieldset class="space-y-3">
      <legend class="text-sm font-medium">主题色</legend>
      <div class="flex flex-wrap gap-3">
        <Button
          v-for="theme in themes"
          :key="theme.id"
          :variant="currentTheme === theme.id ? 'default' : 'outline'"
          :aria-pressed="currentTheme === theme.id"
          @click="setTheme(theme.id)"
          >{{ theme.label }}</Button
        >
      </div>
    </fieldset>
    <p class="text-sm text-muted-foreground" aria-live="polite">当前主题：{{ currentLabel }}</p>
    <p v-if="storageError" role="status" class="text-sm text-danger">{{ storageError }}</p>
    <Button variant="ghost" class="justify-self-start" @click="resetTheme">恢复默认主题</Button>
  </div>
</template>
