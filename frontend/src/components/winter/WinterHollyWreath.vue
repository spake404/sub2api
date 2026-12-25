<template>
  <span
    v-if="showHatsAndBadges"
    class="pointer-events-none absolute -inset-1 z-10 select-none"
    aria-hidden="true"
  >
    <!-- Subtle festive pine & gold ring around avatar -->
    <span class="absolute inset-0.5 rounded-[13px] ring-1 ring-emerald-700/35 dark:ring-emerald-400/40" />
    <!-- Holly leaves & triple berries clasp at bottom-right corner -->
    <svg
      viewBox="0 0 28 24"
      class="absolute -bottom-1 -right-1.5 h-4 w-[18px] drop-shadow-[0_1px_2px_rgba(15,23,42,0.28)]"
      fill="none"
    >
      <path
        d="M13 14C9 10 4 11 2 15C5.5 16.2 8.5 18.8 12.5 16.5Z"
        fill="#15803d"
        stroke="#14532d"
        stroke-width="0.8"
      />
      <path
        d="M15 14C19 9.5 24 10.5 26.2 14.5C22.8 16 19.6 18.6 15.5 16.4Z"
        fill="#16a34a"
        stroke="#14532d"
        stroke-width="0.8"
      />
      <circle cx="12.5" cy="15.8" r="2.5" fill="#e11d48" />
      <circle cx="16.2" cy="15.6" r="2.4" fill="#be123c" />
      <circle cx="14.4" cy="12.8" r="2.6" fill="#f43f5e" />
      <circle cx="13.7" cy="12.1" r="0.8" fill="rgba(255,255,255,0.75)" />
    </svg>
  </span>
</template>

<script setup lang="ts">
import { useWinterTheme } from '@/composables/useWinterTheme'

const { showHatsAndBadges } = useWinterTheme()
</script>
