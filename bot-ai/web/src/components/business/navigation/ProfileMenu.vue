<script setup lang="ts">
/**
 * 公共个人入口：复用 shadcn 菜单和内部 ProfileSmile，协调悬停、键盘焦点和按下状态。
 * settings / navigation 事件仅请求父级打开共享设置；无账户服务时明确显示未配置。
 * side 决定菜单打开方向，无插槽及公开方法；菜单开关由 Reka 管理；装饰状态仅在本实例存在，不持久化、不进入 Pinia。
 */
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import { computed, ref } from 'vue'
import ProfileSmile from './ProfileSmile.vue'

/** 根据停靠位置将菜单展开在界面内侧。 */
defineProps<{
  /** 菜单首选展开方向。 */ side: 'left' | 'right' | 'bottom'
  /** 本机资料名，空串时使用默认。 */ profileName?: string
}>()

/** 菜单打开期间保持微笑，默认关闭。 */
const menuOpen = ref(false)
/** 指针是否停留在随密度变化的按钮区域，默认 false。 */
const hovered = ref(false)
/** 是否具有可见键盘焦点，指针点击不强制进入此状态。 */
const focused = ref(false)
/** 指针或键盘正在按下；离开、取消和失焦时清除。 */
const pressed = ref(false)
/** 菜单、悬停、键盘焦点共同控制交互微笑。 */
const engaged = computed(() => menuOpen.value || hovered.value || focused.value)

/** 更新键盘焦点可见性，兼容 Reka 关闭菜单后的焦点恢复。
 * @param event 原生焦点事件，目标为菜单触发按钮。
 */
function updateFocus(event: FocusEvent): void {
  focused.value = (event.currentTarget as HTMLElement).matches(':focus-visible')
}

/** 仅空格和回车触发键盘按下反馈，不拦截菜单自身键盘语义。
 * @param event 按键事件，其他按键不改变表情。
 */
function pressKey(event: KeyboardEvent): void {
  if (event.key === ' ' || event.key === 'Enter') pressed.value = true
}

/** 菜单动作由应用外壳协调，不在本组件创建其他设置实例。 */
const emit = defineEmits<{
  /** 编辑当前本机账户资料。 */ profile: []
  /** 打开主题设置，不携带账户或任务数据。 */
  settings: []
  /** 打开悬浮导航偏好，不立即切换页面。 */
  navigation: []
}>()
</script>

<template>
  <DropdownMenu v-model:open="menuOpen">
    <DropdownMenuTrigger as-child>
      <Button
        variant="ghost"
        size="icon-lg"
        class="profile-trigger rounded-full p-0"
        aria-label="个人菜单"
        title="个人菜单"
        @pointerenter="hovered = true"
        @pointerleave="
          hovered = false;
          pressed = false
        "
        @pointerdown="pressed = true"
        @pointerup="pressed = false"
        @pointercancel="pressed = false"
        @focus="updateFocus"
        @blur="
          focused = false;
          pressed = false
        "
        @keydown="pressKey"
        @keyup="pressed = false"
      >
        <ProfileSmile :engaged="engaged" :pressed="pressed" />
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent :side="side" :side-offset="12" align="end" class="w-52">
      <DropdownMenuLabel>{{ profileName || '本地工作台' }}</DropdownMenuLabel>
      <p class="px-2 pb-2 text-xs text-muted-foreground">本机个人资料</p>
      <DropdownMenuSeparator />
      <DropdownMenuItem @select="emit('settings')">主题设置</DropdownMenuItem>
      <DropdownMenuItem @select="emit('navigation')">悬浮导航设置</DropdownMenuItem>
      <DropdownMenuItem @select="emit('profile')">本机账户</DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
