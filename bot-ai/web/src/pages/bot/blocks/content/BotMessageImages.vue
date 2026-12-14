<script setup lang="ts">
/** Bot 消息图片私有区块，从同源读取缩略显示与原图下载，基于现有 Dialog 管理预览焦点。 */
import { shallowRef } from 'vue'
import { Download } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger
} from '@/components/ui/dialog'
import { botImageURL, type BotImage } from '@/services/bot-images'

/** 归档和已确认流式消息共用的图片附件。 */
defineProps<{
  /** 同源原图校验所用的 Bot 身份。 */ botId: string
  /** SQLite 本轮实际绑定的图片列表，按选择顺序。 */ images: readonly BotImage[]
}>()
/** 远程无法读取的图片身份。 */
const errors = shallowRef<ReadonlySet<string>>(new Set())

/** 标记无法读取的原图并显示明确状态。
 * @param id 未加载成功的图片。
 */
function markUnavailable(id: string): void {
  errors.value = new Set(errors.value).add(id)
}
</script>

<template>
  <div class="mt-2 flex max-w-full flex-wrap gap-2" aria-label="已发送图片" role="group">
    <Dialog v-for="image in images" :key="image.id">
      <p v-if="errors.has(image.id)" class="text-xs text-muted-foreground">
        {{ image.name }} · 图片不可用
      </p>
      <DialogTrigger v-else as-child>
        <Button
          type="button"
          size="sm"
          variant="outline"
          class="h-auto max-w-full overflow-hidden p-0"
          :aria-label="'预览 ' + image.name"
        >
          <img
            :src="botImageURL(botId, image.id)"
            :alt="image.name"
            class="h-24 max-w-40 object-cover"
            loading="lazy"
            @error="markUnavailable(image.id)"
          />
        </Button>
      </DialogTrigger>
      <DialogContent class="max-h-[90vh] max-w-[92vw] overflow-auto sm:max-w-[min(92vw,900px)]">
        <DialogTitle class="truncate pe-8">{{ image.name }}</DialogTitle>
        <DialogDescription class="sr-only">已发送图片的原图预览与下载</DialogDescription>
        <img
          v-if="!errors.has(image.id)"
          :src="botImageURL(botId, image.id)"
          :alt="image.name"
          class="mx-auto max-h-[68vh] max-w-full object-contain"
          @error="markUnavailable(image.id)"
        />
        <p v-else class="text-sm text-muted-foreground">图片不可用</p>
        <div class="flex justify-end">
          <Button v-if="!errors.has(image.id)" type="button" size="sm" variant="outline" as-child>
            <a :href="botImageURL(botId, image.id, true)" :download="image.name"
              ><Download :size="16" aria-hidden="true" />下载图片</a
            >
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  </div>
</template>
