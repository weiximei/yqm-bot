<script setup lang="ts">
/** 主 Bot 名称对话框。未保存的输入由首页持有，弹窗只处理输入、取消和提交。 */
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'

/** 互斥编辑弹窗的开关。 */
const open = defineModel<boolean>('open', { required: true })
/** 未提交的名称文本。 */
const name = defineModel<string>('name', { required: true })
/** 写入状态与错误由页面提供。 */
defineProps<{
  /** 已在写入时禁用重复提交。 */ busy: boolean
  /** 写入失败说明，正常为空。 */ error: string
}>()
/** 页面负责服务端保存。 */
const emit = defineEmits<{ /** 提交当前名称。 */ save: [] }>()
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="sm:max-w-sm">
      <DialogHeader>
        <DialogTitle>编辑名称</DialogTitle>
        <DialogDescription>修改主对话在列表和标题中的名称。</DialogDescription>
      </DialogHeader>
      <form class="grid gap-4" @submit.prevent="emit('save')">
        <Input v-model="name" aria-label="主 Bot 名称" :maxlength="40" :disabled="busy" />
        <p v-if="error" role="alert" class="text-sm text-danger">{{ error }}</p>
        <div class="flex justify-end gap-2">
          <Button type="button" variant="outline" :disabled="busy" @click="open = false"
            >取消</Button
          >
          <Button type="submit" :disabled="busy || !name.trim()">保存名称</Button>
        </div>
      </form>
    </DialogContent>
  </Dialog>
</template>
