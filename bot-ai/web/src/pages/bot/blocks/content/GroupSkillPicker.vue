<script setup lang="ts">
/** 群聊输入私有区块。在已选受众内逐人分配，未勾选的成员无技能引用，变更受众后清空。 */
import { computed, ref, watch } from 'vue'
import SkillPicker from '@/components/business/conversation/SkillPicker.vue'
import { SelectionMode, type SkillSelection } from '@/services/skill-center'
import type { BotEntry } from '../../types'
/** 父页面提供本轮确定的成员清单。 */
const props = defineProps<{
  /** 群身份。 */ owner: string
  /** 已有会话。 */ conversation: string
  /** 已选择的有效接收者。 */ recipients: readonly BotEntry[]
  /** 等待提交期间禁止改动。 */ disabled: boolean
}>()
/** 父页面持有的整轮分配。 */
const selection = defineModel<SkillSelection>()
/** 用户明确开启技能分配的接收者。 */
const enabled = ref<string[]>([])
/** 按接收者保存的独立草稿。 */
const choices = ref<Record<string, SkillSelection | undefined>>({})
/** 只在真实受众或会话变化时失效。 */
const identity = computed(() =>
  JSON.stringify([props.owner, props.conversation, props.recipients.map((x) => x.id)])
)
watch(
  identity,
  () => {
    enabled.value = []
    choices.value = {}
    selection.value = undefined
  },
  { immediate: true }
)
watch(
  [enabled, choices],
  () => {
    const items = enabled.value.flatMap((id) => choices.value[id]?.items ?? [])
    const memberPreviews = Object.fromEntries(
      enabled.value.map((id) => [id, choices.value[id]?.previewId ?? ''])
    )
    selection.value = items.length
      ? { mode: SelectionMode.Explicit, items, memberPreviews }
      : undefined
  },
  { deep: true }
)
</script>
<template>
  <details class="bot-reading-column max-h-44 overflow-y-auto px-2 text-xs text-muted-foreground">
    <summary class="cursor-pointer py-1">
      按成员分配技能 · 已选 {{ selection?.items?.length ?? 0 }} 人
    </summary>
    <fieldset :disabled="disabled" class="grid gap-1">
      <div v-for="member in recipients" :key="member.id" class="flex flex-wrap items-center gap-2">
        <label class="flex items-center gap-2"
          ><input type="checkbox" v-model="enabled" :value="member.id" class="accent-primary" />{{
            member.name
          }}</label
        >
        <SkillPicker
          v-if="enabled.includes(member.id)"
          v-model="choices[member.id]"
          manual
          :target="{ ownerId: owner, conversationId: conversation, memberId: member.id }"
        />
      </div>
    </fieldset>
  </details>
</template>
