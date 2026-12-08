<template>
  <section class="card space-y-4 rounded-2xl p-5">
    <!-- 一级:平台 -->
    <div class="flex flex-wrap items-center gap-2">
      <button
        v-for="p in ['all', ...platforms]"
        :key="`platform-${p}`"
        type="button"
        class="plaza-platform-pill inline-flex items-center gap-2 rounded-full px-4 py-1.5 text-sm font-medium transition-all"
        :class="platform === p ? 'plaza-platform-pill-active' : 'plaza-platform-pill-idle'"
        @click="$emit('update:platform', p)"
      >
        <PlatformIcon v-if="p !== 'all'" :platform="p as GroupPlatform" size="xs" />
        <span>{{ p === 'all' ? t('modelPlaza.filters.all') : formatPlatformName(p) }}</span>
      </button>
    </div>

    <!-- 二级:大分组卡片 -->
    <div class="flex flex-wrap items-stretch gap-3">
      <button
        type="button"
        class="plaza-group-card flex min-w-[200px] flex-col justify-between rounded-2xl border px-4 py-3.5 text-left transition-all sm:min-w-[228px]"
        :class="groupId === 'all' ? 'plaza-group-card-active' : 'plaza-group-card-idle'"
        @click="$emit('update:groupId', 'all')"
      >
        <div class="flex items-center justify-between gap-2">
          <span class="text-sm font-semibold text-[var(--ed-text)]">{{ t('modelPlaza.filters.all') }}</span>
          <span
            v-if="groupId === 'all'"
            class="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full border border-current text-[10px]"
            aria-hidden="true"
          >
            <Icon name="check" size="xs" :stroke-width="2.5" />
          </span>
        </div>
        <span class="mt-1.5 text-xs text-[var(--ed-text-muted)]">
          {{ t('editorial.plaza.allGroupsHint', { count: visibleGroups.length }) }}
        </span>
      </button>

      <button
        v-for="g in visibleGroups"
        :key="`group-${g.id}`"
        type="button"
        class="plaza-group-card flex min-w-[210px] flex-col justify-between rounded-2xl border px-4 py-3.5 text-left transition-all sm:min-w-[240px]"
        :class="groupId === g.id ? 'plaza-group-card-active' : 'plaza-group-card-idle'"
        @click="$emit('update:groupId', g.id)"
      >
        <div class="flex items-center justify-between gap-2">
          <span class="truncate text-sm font-semibold text-[var(--ed-text)]">{{ g.name }}</span>
          <span
            v-if="groupId === g.id"
            class="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full border border-current text-[10px]"
            aria-hidden="true"
          >
            <Icon name="check" size="xs" :stroke-width="2.5" />
          </span>
        </div>
        <span class="editorial-tabular mt-1.5 text-xs text-[var(--ed-text-muted)]">
          {{ t('editorial.plaza.effectiveRate', { rate: g.rate }) }}
        </span>
      </button>
    </div>

    <!-- 模型名搜索 -->
    <div class="relative w-full sm:w-80">
      <Icon
        name="search"
        size="sm"
        class="absolute left-3 top-1/2 -translate-y-1/2 text-[var(--ed-text-muted)]"
      />
      <input
        :value="search"
        type="text"
        :placeholder="t('modelPlaza.filters.searchPlaceholder')"
        class="input rounded-xl py-2 pl-9 pr-9 text-sm"
        @input="$emit('update:search', ($event.target as HTMLInputElement).value)"
      />
      <button
        v-if="search"
        type="button"
        class="absolute right-2.5 top-1/2 -translate-y-1/2 text-[var(--ed-text-muted)] transition-colors hover:text-[var(--ed-text)]"
        @click="$emit('update:search', '')"
      >
        <Icon name="x" size="xs" class="h-3.5 w-3.5" />
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import type { GroupPlatform } from '@/types'

const props = defineProps<{
  /** 数据中出现的平台(去重排序后)。 */
  platforms: string[]
  /** 全量分组(含平台与生效倍率)。 */
  groups: Array<{ id: number; name: string; platform: string; rate: number }>
  platform: string
  groupId: number | 'all'
  /** 模型名搜索词(纯前端过滤)。 */
  search: string
}>()

defineEmits<{
  'update:platform': [value: string]
  'update:groupId': [value: number | 'all']
  'update:search': [value: string]
}>()

const { t } = useI18n()

const visibleGroups = computed(() =>
  props.platform === 'all'
    ? props.groups
    : props.groups.filter((g) => g.platform === props.platform)
)

const platformLabels: Record<string, string> = {
  openai: 'OpenAI',
  gemini: 'Gemini',
  anthropic: 'Claude',
  deepseek: 'DeepSeek',
  grok: 'Grok'
}

function formatPlatformName(platform: string): string {
  return platformLabels[platform.toLowerCase()] ?? platform
}
</script>

<style scoped>
.plaza-platform-pill-idle {
  background: var(--ed-surface);
  color: var(--ed-text-secondary);
  border: 1px solid var(--ed-border);
}
.plaza-platform-pill-idle:hover {
  background: var(--ed-surface-subtle);
  color: var(--ed-text);
  border-color: var(--ed-border-strong);
}
.plaza-platform-pill-active {
  background: #18181b;
  color: #ffffff;
  border: 1px solid #18181b;
  box-shadow: 0 2px 6px rgba(17, 24, 39, 0.16);
}
.plaza-group-card-idle {
  background: var(--ed-surface);
  border-color: var(--ed-border);
}
.plaza-group-card-idle:hover {
  background: var(--ed-surface-subtle);
  border-color: var(--ed-border-strong);
}
.plaza-group-card-active {
  background: var(--ed-surface);
  border-color: #18181b;
  color: #18181b;
  box-shadow: 0 2px 10px rgba(17, 24, 39, 0.08);
}
</style>

<style>
html.dark .plaza-platform-pill-active {
  background: #f3f4f6;
  color: #111827;
  border-color: #f3f4f6;
}
html.dark .plaza-group-card-active {
  border-color: #f3f4f6;
  color: #f3f4f6;
}
</style>
