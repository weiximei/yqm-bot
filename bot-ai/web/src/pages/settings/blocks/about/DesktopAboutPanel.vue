<script setup lang="ts">
/** 桌面设置私有关于区块，从原生壳读取品牌作者和构建版本。无 Props、事件或插槽。 */
import icon from '@/assets/brand/yqmtoat.png'
import { desktopApplication } from '@/services/desktop-updates'
import { desktopAppName } from '@/services/desktop-workbench'

/** 桌面应用的发布信息，由原生预加载提供。 */
const application = desktopApplication()
/** 当前桌面包的品牌名称。 */
const name = desktopAppName()
</script>

<template>
  <section v-if="application" class="settings-card flex items-center gap-4 p-5">
    <img :src="icon" alt="" width="56" height="56" class="size-14 rounded-xl" />
    <div class="min-w-0 space-y-2">
      <h2 class="text-lg font-semibold">{{ name }}</h2>
      <dl class="space-y-1 text-sm text-muted-foreground">
        <div v-if="application.author" class="flex gap-3">
          <dt>作者</dt>
          <dd>{{ application.author }}</dd>
        </div>
        <div class="flex gap-3">
          <dt>当前版本</dt>
          <dd>{{ application.version || '开发构建' }}</dd>
        </div>
      </dl>
    </div>
  </section>
</template>
