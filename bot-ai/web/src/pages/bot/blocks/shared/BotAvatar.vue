<script setup lang="ts">
/** Bot 页面私有角色头像：按设计原图和精确裁切注册表显示，无事件、插槽或公开方法。
 * group 用当前群聊真实成员的前两位头像组合，不用固定的无关头像替代。
 */
import { computed } from 'vue'
import { BotAvatarKind } from '../../types'
import original from '@/assets/bot/avatars.png'
import extra from '@/assets/bot/extra-avatars.png'

import { avatarOptions, portraitOptions } from './avatars'
/** 展示契约，默认研究头像、40px；没有匹配时显示可访问缺图文案。 */
const props = withDefaults(
  defineProps<{
    /** 稳定角色身份。 */ kind?: BotAvatarKind
    /** 方形容器尺寸，单位 CSS px。 */ size?: number
    /** 群聊成员头像身份；空数组按单体展示。 */ group?: readonly BotAvatarKind[]
  }>(),
  { kind: BotAvatarKind.Research, size: 40, group: () => [] }
)
/** 原图裁切记录，无匹配时不静默显示其他角色。 */
const option = computed(() => avatarOptions.find((item) => item.id === props.kind))
/** 手绘角色对应独立圆形原图，命中时无需裁切图册。 */
const portrait = computed(() => portraitOptions.find((item) => item.id === props.kind))
/** 幸运头像在设计中有额外裁切，保留 444.44% × 333.33% 几何。 */
const crop = computed(() =>
  option.value
    ? {
        width:
          option.value.id === BotAvatarKind.Clover
            ? '444.44%'
            : option.value.extra
              ? '400%'
              : '300%',
        height:
          option.value.id === BotAvatarKind.Clover
            ? '333.33%'
            : option.value.extra
              ? '300%'
              : '200%',
        left:
          option.value.id === BotAvatarKind.Clover
            ? '-116.67%'
            : String(-option.value.x * 100) + '%',
        top:
          option.value.id === BotAvatarKind.Clover
            ? '-116.67%'
            : String(-option.value.y * 100) + '%'
      }
    : {}
)
</script>

<template>
  <span class="bot-avatar" :style="{ width: size + 'px', height: size + 'px' }" aria-hidden="true">
    <template v-if="group.length">
      <BotAvatar
        v-for="(avatar, index) in group.slice(0, 2)"
        :key="index"
        :kind="avatar"
        :size="size * 0.675"
        :style="{
          position: 'absolute',
          left: index * size * 0.325 + 'px',
          top: index * size * 0.325 + 'px'
        }"
      />
    </template>
    <img
      v-else-if="portrait"
      :src="portrait.source"
      class="inset-0 size-full rounded-full object-cover"
      alt=""
      draggable="false"
    />
    <img
      v-else-if="option"
      :src="option.extra ? extra : original"
      :style="crop"
      alt=""
      draggable="false"
    />
    <span v-else>?</span>
  </span>
</template>

<style scoped>
.bot-avatar {
  position: relative;
  display: inline-block;
  flex-shrink: 0;
}
.bot-avatar > img {
  position: absolute;
  max-width: none;
  pointer-events: none;
}
.bot-avatar:not(:has(.bot-avatar)) {
  overflow: hidden;
}
</style>
