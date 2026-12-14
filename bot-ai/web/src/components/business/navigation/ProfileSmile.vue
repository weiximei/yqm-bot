<script setup lang="ts">
/**
 * 导航内部装饰组件：按 Figma 375:685 的 v2 时间轴驱动原始五官 SVG mask，颜色消费统一主题。
 * engaged 表示悬停、键盘焦点或菜单打开，pressed 优先；无事件、插槽和公开方法。
 * 使用浏览器动画时钟，无计时器和共享 store；不可见时暂停，卸载时取消全部动画。
 */
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useDocumentVisibility, usePreferredReducedMotion, useWindowFocus } from '@vueuse/core'
import face from '@/assets/navigation/profile-face.svg'
import leftEye from '@/assets/navigation/profile-eye-left.svg'
import rightEye from '@/assets/navigation/profile-eye-right.svg'
import mouth from '@/assets/navigation/profile-mouth.svg'

/** 由个人菜单提供的交互状态，不在装饰组件处理点击或焦点。 */
const props = withDefaults(
  defineProps<{
    /** 悬停、键盘聚焦或菜单打开时为 true，默认 false。 */
    engaged?: boolean
    /** 指针或键盘按下期间为 true，优先于 engaged，默认 false。 */
    pressed?: boolean
  }>(),
  { engaged: false, pressed: false }
)
/** 整张笑脸的 28px 变形容器，挂载前为 null。 */
const head = ref<HTMLSpanElement | null>(null)
/** 原始左眼素材，围绕自身中心闭合，挂载前为 null。 */
const eyeLeft = ref<HTMLSpanElement | null>(null)
/** 原始右眼素材，与左眼共用同一时钟，挂载前为 null。 */
const eyeRight = ref<HTMLSpanElement | null>(null)
/** 原始嘴部轮廓，变形独立于主题前景色，不修改 SVG 路径，挂载前为 null。 */
const lips = ref<HTMLSpanElement | null>(null)
/** 系统减少动态效果偏好；开启时只显示常态微笑。 */
const reducedMotion = usePreferredReducedMotion()
/** 页面可见性包含窗口最小化后的隐藏状态，监听随组件释放。 */
const visibility = useDocumentVisibility()
/** 窗口是否活动；macOS 原生隐藏未及时更新可见性时仍停止装饰动画。 */
const windowFocused = useWindowFocus()
/** 页面不可见或窗口失焦时暂停装饰动画，不影响菜单和业务执行。 */
const paused = computed(() => visibility.value === 'hidden' || !windowFocused.value)
/** 当前最多四条动画，切换状态前取消，不积累 finished 回调。 */
let animations: Animation[] = []
/** 动画代次，阻止已取消的退场动画再次启动空闲循环。 */
let revision = 0
/** 上一次按下状态，用于释放时采用设计指定的 180ms。 */
let wasPressed = false
/** 空闲时间轴总长，单位 ms；包含 3200ms 静止和 1200ms 动作。 */
const idleDuration = 4400

/** 取消当前动画；调用方在取消前读取当前姿态，保证交互衔接不跳变。 */
function cancelAnimations(): void {
  revision += 1
  for (const animation of animations) animation.cancel()
  animations = []
}

/** 启动同步空闲循环；仅在无交互且未开启减少动态效果时调用。 */
function startIdle(): void {
  if (!head.value || !eyeLeft.value || !eyeRight.value) return
  cancelAnimations()
  const headFrames: Keyframe[] = [
    { transform: 'none', offset: 0 },
    { transform: 'none', offset: 3200 / idleDuration, easing: 'ease-out' },
    { transform: 'translateY(-3px) rotate(6deg) scale(1.08)', offset: 3440 / idleDuration },
    {
      transform: 'translateY(-3px) rotate(6deg) scale(1.08)',
      offset: 3960 / idleDuration,
      easing: 'ease-in-out'
    },
    { transform: 'none', offset: 1 }
  ]
  // 闭合 60ms、保持 60ms、睁开 80ms；两次闭眼之间保持睁眼 120ms。
  const eyeFrames: Keyframe[] = [
    { transform: 'scaleY(1)', offset: 0 },
    { transform: 'scaleY(1)', offset: 3440 / idleDuration },
    { transform: 'scaleY(0.08)', offset: 3500 / idleDuration },
    { transform: 'scaleY(0.08)', offset: 3560 / idleDuration },
    { transform: 'scaleY(1)', offset: 3640 / idleDuration },
    { transform: 'scaleY(1)', offset: 3760 / idleDuration },
    { transform: 'scaleY(0.08)', offset: 3820 / idleDuration },
    { transform: 'scaleY(0.08)', offset: 3880 / idleDuration },
    { transform: 'scaleY(1)', offset: 3960 / idleDuration },
    { transform: 'scaleY(1)', offset: 1 }
  ]
  const options: KeyframeAnimationOptions = { duration: idleDuration, iterations: Infinity }
  animations = [
    head.value.animate(headFrames, options),
    eyeLeft.value.animate(eyeFrames, options),
    eyeRight.value.animate(eyeFrames, options)
  ]
  // 显式对齐头部和双眼，避免分别创建时的起点偏差。
  const startTime = document.timeline.currentTime
  for (const animation of animations) animation.startTime = startTime
}

/**
 * 从当前可见姿态平滑进入目标状态，随后在空闲时重启完整静止阶段。
 * 减少动态效果时同步取消动画；不存在元素时安全返回，不影响菜单。
 */
function updateMotion(): void {
  if (!head.value || !eyeLeft.value || !eyeRight.value || !lips.value) return
  const targets = [head.value, eyeLeft.value, eyeRight.value, lips.value]
  const current = targets.map((element) => getComputedStyle(element).transform)
  cancelAnimations()
  if (reducedMotion.value === 'reduce') {
    for (const element of targets) element.style.transform = 'none'
    wasPressed = false
    return
  }
  const duration = props.pressed ? 120 : wasPressed ? 180 : props.engaged ? 240 : 220
  wasPressed = props.pressed
  const expressions = [
    props.pressed
      ? 'translateY(1px) scale(0.94)'
      : props.engaged
        ? 'translateY(-3px) rotate(8deg) scale(1.12)'
        : 'none',
    props.engaged ? 'translateY(-1px)' : 'none',
    props.engaged ? 'translateY(-1px)' : 'none',
    props.engaged ? 'scale(1.22, 1.15)' : 'none'
  ]
  animations = targets.map((element, index) =>
    element.animate([{ transform: current[index] }, { transform: expressions[index] }], {
      duration,
      easing: 'ease-out',
      fill: 'forwards'
    })
  )
  const generation = revision
  // cancel() 拒绝 finished 是正常的交互抢占；消化它，不制造未处理异常。
  void animations[0]!.finished.then(
    () => {
      if (generation === revision && !props.engaged && !props.pressed) startIdle()
    },
    () => {}
  )
  if (paused.value) for (const animation of animations) animation.pause()
}

onMounted(() => {
  if (props.engaged || props.pressed) updateMotion()
  else if (reducedMotion.value !== 'reduce') startIdle()
  watch([() => props.engaged, () => props.pressed, reducedMotion], updateMotion)
  watch(
    paused,
    (inactive) => {
      for (const animation of animations) {
        if (inactive && animation.playState === 'running') animation.pause()
        else if (!inactive && animation.playState === 'paused') animation.play()
      }
    },
    { immediate: true }
  )
})
onBeforeUnmount(cancelAnimations)
</script>

<template>
  <span ref="head" class="profile-face" aria-hidden="true">
    <span class="profile-layer face-base" :style="{ maskImage: `url(${JSON.stringify(face)})` }" />
    <span
      ref="eyeLeft"
      class="profile-layer face-eye eye-left"
      :style="{ maskImage: `url(${JSON.stringify(leftEye)})` }"
    />
    <span
      ref="eyeRight"
      class="profile-layer face-eye eye-right"
      :style="{ maskImage: `url(${JSON.stringify(rightEye)})` }"
    />
    <span
      ref="lips"
      class="profile-layer face-mouth"
      :style="{ maskImage: `url(${JSON.stringify(mouth)})` }"
    />
  </span>
</template>

<style scoped>
.profile-face {
  position: relative;
  display: block;
  width: 28px;
  height: 28px;
  transform-origin: center;
  pointer-events: none;
}
.profile-layer {
  position: absolute;
  display: block;
  mask-repeat: no-repeat;
  mask-position: center;
  mask-size: contain;
  transform-origin: center;
}
.face-base {
  inset: 0;
  width: 28px;
  height: 28px;
  background: var(--primary);
}
.face-eye,
.face-mouth {
  background: var(--primary-foreground);
}
.face-eye {
  width: 2.5px;
  height: 3.125px;
  top: 8.6875px;
}
.eye-left {
  left: 9px;
}
.eye-right {
  left: 16.5px;
}
.face-mouth {
  width: 12.2501px;
  height: 4.75007px;
  top: 15.375px;
  left: 7.875px;
}
</style>
