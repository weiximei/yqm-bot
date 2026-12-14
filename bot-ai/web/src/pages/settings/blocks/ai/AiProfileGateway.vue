<script setup lang="ts">
/** AI 设置私有网关区。将地址、认证和模型别名映射到同一连接草稿；
 * 保存、加密以及校验仍由父级和 Go 处理。无网络请求或独立存储。
 * 目录快捷入口可通过 startExpanded 直接展开地址与凭据表单。
 */
import { computed, ref, useId } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import SettingsSelect from '@/components/business/settings/SettingsSelect.vue'
import type { AIProfileEnvironment } from '@/services/ai-profiles'
import { gatewayFields, type GatewayVariable, type ProfileGateway } from './profile-gateway'

/** 连接的完整环境变量草稿，写入专用字段时沿用其他项。 */
const variables = defineModel<AIProfileEnvironment[]>({ required: true })
/** 快捷入口打开新草稿时直接显示表单。 */
const props = defineProps<{
  /** 已核对的网关配置项及其环境变量映射。 */ gateway: ProfileGateway
  /** 首次挂载时是否展开。省略时沿用已配置状态。 */ startExpanded?: boolean
}>()

/** 每条连接最多允许保存 32 项变量。 */
const environmentLimit = 32
/** 为专用字段建立独立的标签关联。 */
const fieldId = useId()
/** 用户显式选择的凭据类型。 */
const preferredCredential = ref<GatewayVariable>()
/** 当前工具的专用变量，用于显示配置状态。 */
const fields = computed(() => gatewayFields(props.gateway))
/** 是否存在专用变量内容或已保存值。 */
const configured = computed(() =>
  variables.value.some((variable) => fields.value.has(variable.name))
)
/** 有配置的连接和快捷新增草稿打开时直接显示编辑区。 */
const initiallyOpen = props.startExpanded || configured.value
/** 优先显示已选或已配置凭据，其次是当前工具第一种认证方式。 */
const credential = computed(
  () =>
    preferredCredential.value ??
    props.gateway.credentials.find(({ value }) => valueOf(value))?.value ??
    props.gateway.credentials[0]?.value
)
/** 同时保存多个凭据时引导切换类型。 */
const hasMultipleCredentials = computed(
  () => props.gateway.credentials.filter(({ value }) => valueOf(value)).length > 1
)

/** 在同一连接草稿查找对应字段。
 * @param name Go 接口定义的环境变量名。
 * @returns 草稿值或已存储标记，未配置则为空。
 */
function valueOf(name: GatewayVariable | undefined): AIProfileEnvironment | undefined {
  return variables.value.find((variable) => variable.name === name)
}

/** 判断新字段是否达到当前连接变量上限。
 * @param name 当前输入所属字段。
 * @returns 达到上限且该字段还不存在时为真。
 */
function atLimit(name: GatewayVariable): boolean {
  return variables.value.length >= environmentLimit && !valueOf(name)
}

/** 新增或修改专用字段，已有密文留空时保留。
 * @param name 字段名称。
 * @param input 用户刚输入的值。
 */
function update(name: GatewayVariable, input: string | number): void {
  const existing = valueOf(name)
  const value = String(input)
  if (!existing) {
    if (!atLimit(name) && value)
      variables.value = [...variables.value, { name, stored: false, value }]
    return
  }
  if (!value && !existing.stored) {
    clear(name)
    return
  }
  variables.value = variables.value.map((item) => (item.name === name ? { ...item, value } : item))
}

/** 明确从草稿删除某项，保存后 Go 删除对应值。
 * @param name 用户要清除的配置项。
 */
function clear(name: GatewayVariable): void {
  variables.value = variables.value.filter((item) => item.name !== name)
}

/** 切换正在查看的凭据类型，保留另一字段的数据。
 * @param value 下拉框的选项值。
 */
function chooseCredential(value: string): void {
  const next = props.gateway.credentials.find((option) => option.value === value)
  if (next) preferredCredential.value = next.value
}
</script>

<template>
  <details class="profile-gateway" :open="initiallyOpen || undefined">
    <summary>
      <span>第三方网关</span>
      <span v-if="configured" class="settings-caption ml-auto">已有配置</span>
      <SettingsIcon class="gateway-chevron" name="chevron" :size="16" />
    </summary>
    <div class="gateway-fields">
      <div class="grid min-w-0 gap-1">
        <label :for="`${fieldId}-url`">网关地址</label>
        <div class="flex gap-1">
          <Input
            :id="`${fieldId}-url`"
            :model-value="valueOf(gateway.url)?.value ?? ''"
            :placeholder="valueOf(gateway.url)?.stored ? '已保存，留空沿用' : 'https://…'"
            :disabled="atLimit(gateway.url)"
            type="url"
            autocomplete="off"
            @update:model-value="update(gateway.url, $event)"
          />
          <Button
            v-if="valueOf(gateway.url)?.stored"
            variant="ghost"
            aria-label="移除网关地址"
            @click="clear(gateway.url)"
            >移除</Button
          >
        </div>
      </div>
      <div
        v-if="credential"
        class="gateway-auth-fields"
        :class="{ 'gateway-auth-single': gateway.credentials.length === 1 }"
      >
        <div v-if="gateway.credentials.length > 1" class="grid min-w-0 gap-1">
          <span>凭据类型</span>
          <SettingsSelect
            class="w-full min-w-0"
            label="网关凭据类型"
            :model-value="credential"
            :options="gateway.credentials"
            @update:model-value="chooseCredential"
          />
        </div>
        <div class="grid min-w-0 gap-1">
          <label :for="`${fieldId}-credential`">网关凭据</label>
          <div class="flex gap-1">
            <Input
              :id="`${fieldId}-credential`"
              :model-value="valueOf(credential)?.value ?? ''"
              type="password"
              autocomplete="new-password"
              :placeholder="
                valueOf(credential)?.stored ? '已保存，留空沿用' : '输入服务商提供的凭据'
              "
              :disabled="atLimit(credential)"
              @update:model-value="update(credential, $event)"
            />
            <Button
              v-if="valueOf(credential)?.stored"
              variant="ghost"
              aria-label="移除当前网关凭据"
              @click="clear(credential)"
              >移除</Button
            >
          </div>
        </div>
      </div>
      <p v-if="hasMultipleCredentials" class="settings-caption">
        已配置两种凭据，可切换类型分别编辑。
      </p>
      <p v-if="variables.length >= environmentLimit" class="settings-caption">
        当前连接已达到 32 项环境变量。
      </p>
      <details v-if="gateway.headers" class="gateway-models">
        <summary>
          <span>请求头</span>
          <SettingsIcon class="gateway-chevron" name="chevron" :size="16" />
        </summary>
        <div class="grid min-w-0 gap-1">
          <p class="settings-caption">每行一个，请填写名称和值。重新输入将替换整组请求头。</p>
          <Textarea
            aria-label="自定义请求头"
            :model-value="valueOf(gateway.headers)?.value ?? ''"
            :placeholder="valueOf(gateway.headers)?.stored ? '已保存，留空沿用' : 'X-API-Key: 值'"
            :disabled="atLimit(gateway.headers)"
            autocomplete="off"
            spellcheck="false"
            maxlength="8192"
            @update:model-value="update(gateway.headers!, $event)"
          />
          <Button
            v-if="valueOf(gateway.headers)?.stored"
            class="justify-self-end"
            variant="ghost"
            @click="clear(gateway.headers!)"
            >移除请求头</Button
          >
        </div>
      </details>
      <details v-if="gateway.models.length" class="gateway-models">
        <summary>
          <span>网关模型映射</span>
          <SettingsIcon class="gateway-chevron" name="chevron" :size="16" />
        </summary>
        <div class="gateway-model-grid">
          <div v-for="field in gateway.models" :key="field.name" class="grid min-w-0 gap-1">
            <label :for="`${fieldId}-${field.name}`">{{ field.label }}</label>
            <div class="flex gap-1">
              <Input
                :id="`${fieldId}-${field.name}`"
                :model-value="valueOf(field.name)?.value ?? ''"
                :placeholder="valueOf(field.name)?.stored ? '已保存，留空沿用' : '沿用工具配置'"
                :disabled="atLimit(field.name)"
                @update:model-value="update(field.name, $event)"
              />
              <Button
                v-if="valueOf(field.name)?.stored"
                variant="ghost"
                :aria-label="'移除' + field.label"
                @click="clear(field.name)"
                >移除</Button
              >
            </div>
          </div>
        </div>
      </details>
    </div>
  </details>
</template>

<style scoped>
.profile-gateway {
  min-width: 0;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface);
}
.profile-gateway summary {
  display: flex;
  min-height: 36px;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  cursor: pointer;
  font-weight: 500;
}
.profile-gateway summary::-webkit-details-marker {
  display: none;
}
.gateway-chevron {
  color: var(--muted-foreground);
}
.gateway-chevron:last-child {
  margin-left: auto;
}
.settings-caption + .gateway-chevron {
  margin-left: 0;
}
details[open] > summary .gateway-chevron {
  transform: rotate(180deg);
}
.gateway-fields {
  display: grid;
  gap: 10px;
  border-top: 1px solid var(--border);
  padding: 10px;
}
.gateway-auth-fields,
.gateway-model-grid {
  display: grid;
  align-items: start;
  gap: 8px;
  min-width: 0;
}
.gateway-auth-fields {
  grid-template-columns: minmax(0, 132px) minmax(0, 1fr);
}
.gateway-auth-single {
  grid-template-columns: minmax(0, 1fr);
}
.gateway-models {
  min-width: 0;
  border-top: 1px solid var(--border);
}
.gateway-models > summary {
  padding-inline: 0;
}
.gateway-model-grid {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
@media (max-width: 520px) {
  .gateway-auth-fields,
  .gateway-model-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
