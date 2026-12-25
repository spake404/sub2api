<template>
  <button
    type="button"
    class="winter-toggle-pill inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium transition-all"
    :class="[
      portal
        ? winterState.enabled
          ? 'winter-toggle-portal-on'
          : 'winter-toggle-portal-off'
        : winterState.enabled
          ? 'winter-toggle-on'
          : 'winter-toggle-off',
    ]"
    :aria-pressed="winterState.enabled"
    :title="winterState.enabled ? '点击关闭冬日圣诞氛围装饰' : '点击开启冬日圣诞氛围装饰'"
    data-testid="winter-atmosphere-toggle"
    @click="toggleWinter"
  >
    <span class="text-[13px] leading-none" aria-hidden="true">❄️</span>
    <span class="hidden sm:inline">冬日氛围</span>
    <span
      class="h-1.5 w-1.5 rounded-full transition-colors"
      :class="winterState.enabled ? 'bg-emerald-500 shadow-[0_0_6px_rgba(16,185,129,0.7)]' : 'bg-gray-400/60'"
      aria-hidden="true"
    />
  </button>
</template>

<script setup lang="ts">
import { useWinterTheme } from '@/composables/useWinterTheme'

withDefaults(
  defineProps<{
    portal?: boolean
  }>(),
  {
    portal: false,
  }
)

const { winterState, toggleWinter } = useWinterTheme()
</script>

<style>
.winter-toggle-on {
  border: 1px solid rgba(21, 128, 61, 0.28);
  background: linear-gradient(135deg, rgba(236, 253, 245, 0.92), rgba(254, 242, 242, 0.85));
  color: #14532d;
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.05);
}
.winter-toggle-on:hover {
  border-color: rgba(21, 128, 61, 0.45);
}

html.dark .winter-toggle-on {
  border-color: rgba(52, 211, 153, 0.38);
  background: linear-gradient(135deg, rgba(6, 78, 59, 0.52), rgba(136, 19, 55, 0.36));
  color: #d1fae5;
}

.winter-toggle-off {
  border: 1px solid var(--ed-border-strong);
  background: var(--ed-surface-subtle);
  color: var(--ed-text-secondary);
}
.winter-toggle-off:hover {
  background: var(--ed-surface-muted);
  color: var(--ed-text);
}

.winter-toggle-portal-on {
  border: 1px solid rgba(52, 211, 153, 0.42);
  background: rgba(16, 185, 129, 0.14);
  color: inherit;
}
.winter-toggle-portal-off {
  border: 1px solid rgba(148, 163, 184, 0.3);
  background: transparent;
  opacity: 0.78;
}
</style>
