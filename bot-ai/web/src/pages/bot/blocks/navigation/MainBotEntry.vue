<script setup lang="ts">
/** 主 Bot 固定入口，复用普通 Bot 列表行并提供品牌头像和改名菜单。 */
import logo from '@/assets/brand/yqmtoat.png'
import { DropdownMenuItem } from '@/components/ui/dropdown-menu'
import BotIcon from '../shared/BotIcon.vue'
import BotListRow from './BotListRow.vue'

/** 入口状态来自 Bot 首页。 */
defineProps<{
  /** 主对话显示名称。 */ name: string
  /** 主对话是否选中。 */ selected: boolean
  /** 可编辑的服务配置是否已读取。 */ editable: boolean
  /** 最新消息摘要，空时不显示预览。 */ preview: string
}>()
/** 页面处理选择及名称编辑。 */
const emit = defineEmits<{
  /** 打开主对话。 */ select: []
  /** 打开编辑名称对话框。 */ rename: []
}>()
</script>

<template>
  <BotListRow
    :name="name"
    :selected="selected"
    :menu-disabled="!editable"
    menu-label="主 Bot 更多操作"
    @select="emit('select')"
  >
    <template #avatar>
      <img :src="logo" alt="" width="40" height="40" class="size-10 object-contain" />
    </template>
    <template v-if="preview" #preview>{{ preview }}</template>
    <template #actions>
      <DropdownMenuItem class="bot-list-menu-action" @select="emit('rename')">
        <BotIcon name="list-edit" :size="16" />编辑名称
      </DropdownMenuItem>
    </template>
  </BotListRow>
</template>
