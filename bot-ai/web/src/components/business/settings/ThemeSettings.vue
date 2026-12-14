<script setup lang="ts">
/**
 * 公共设置业务组件：提供主题色及亮暗策略的即时选择，复用全应用 useTheme 状态。
 * 无 Props、emits、公开方法或业务插槽；开关由 Dialog 内部管理，关闭不撤销选择。
 * 存储失败展示真实提示，页面和 Teleport 同步使用根节点主题，不重挂载页面。
 */
import { Palette } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger
} from '@/components/ui/dialog'
import ThemeSettingsPanel from './ThemeSettingsPanel.vue'
</script>

<template>
  <Dialog>
    <DialogTrigger as-child>
      <Button variant="outline"><Palette class="size-4" />主题设置</Button>
    </DialogTrigger>
    <DialogContent>
      <DialogHeader>
        <DialogTitle>主题设置</DialogTitle>
        <DialogDescription>主题色与亮暗模式独立设置，偏好将在下次启动时恢复。</DialogDescription>
      </DialogHeader>
      <ThemeSettingsPanel />
    </DialogContent>
  </Dialog>
</template>
