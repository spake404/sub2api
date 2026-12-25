<template>
  <div
    v-if="showGarland"
    class="winter-garland-bar pointer-events-none absolute inset-x-0 top-full z-20 h-[15px] overflow-hidden select-none"
    aria-hidden="true"
  >
    <div class="winter-garland-strip flex h-full w-full">
      <svg
        v-for="seg in 14"
        :key="seg"
        viewBox="0 0 180 18"
        preserveAspectRatio="none"
        class="h-full w-[180px] shrink-0 overflow-visible"
        fill="none"
      >
        <!-- Soft pine needle tufts along the header bottom seam -->
        <path
          d="M0 0 L12 4.2 L22 1.2 L36 4.8 L50 1.4 L66 4.5 L82 1.1 L98 4.8 L114 1.3 L130 4.6 L146 1.2 L162 4.5 L180 0 Z"
          class="fill-emerald-800/25 dark:fill-emerald-500/28"
        />
        <!-- Slender draped bronze fairy wire -->
        <path
          d="M0 1.5 Q45 11.5 90 2.2 Q135 11.5 180 1.5"
          class="stroke-stone-500/45 dark:stroke-slate-400/40"
          stroke-width="0.95"
          fill="none"
        />

        <!-- Holly berry mini clasp at valley midpoint -->
        <g transform="translate(90, 2.5)">
          <path d="M0 0 C-3 -1 -5 1 -4 3 C-2 3 -1 2 0 0 Z" fill="#15803d" opacity="0.85" />
          <path d="M0 0 C3 -1 5 1 4 3 C2 3 1 2 0 0 Z" fill="#16a34a" opacity="0.85" />
          <circle cx="0" cy="1.6" r="1.45" fill="#e11d48" />
        </g>

        <!-- Bulb 1: Warm Tungsten Gold -->
        <g class="winter-bulb winter-bulb-a" transform="translate(26, 5.6)">
          <rect x="-1.1" y="-2.2" width="2.2" height="1.6" rx="0.5" fill="#64748b" />
          <circle cx="0" cy="1.5" r="4.6" fill="rgba(251, 191, 36, 0.28)" />
          <ellipse cx="0" cy="1.4" rx="2.1" ry="2.6" fill="#fbbf24" />
          <circle cx="-0.5" cy="0.7" r="0.7" fill="#fffbeb" />
        </g>

        <!-- Delicate ice crystal charm -->
        <g class="opacity-65 dark:opacity-80" transform="translate(58, 7.6)">
          <line x1="0" y1="-3.5" x2="0" y2="3.5" stroke="#7dd3fc" stroke-width="0.85" stroke-linecap="round" />
          <line x1="-3" y1="-1.7" x2="3" y2="1.7" stroke="#7dd3fc" stroke-width="0.85" stroke-linecap="round" />
          <line x1="-3" y1="1.7" x2="3" y2="-1.7" stroke="#7dd3fc" stroke-width="0.85" stroke-linecap="round" />
        </g>

        <!-- Bulb 2: Cranberry Rose -->
        <g class="winter-bulb winter-bulb-b" transform="translate(116, 5.8)">
          <rect x="-1.1" y="-2.2" width="2.2" height="1.6" rx="0.5" fill="#64748b" />
          <circle cx="0" cy="1.5" r="4.6" fill="rgba(244, 63, 94, 0.25)" />
          <ellipse cx="0" cy="1.4" rx="2.1" ry="2.6" fill="#f43f5e" />
          <circle cx="-0.5" cy="0.7" r="0.7" fill="#ffe4e6" />
        </g>

        <!-- Bulb 3: Champagne Emerald / Warm Ivory -->
        <g class="winter-bulb winter-bulb-c" transform="translate(154, 5.4)">
          <rect x="-1.1" y="-2.2" width="2.2" height="1.6" rx="0.5" fill="#64748b" />
          <circle cx="0" cy="1.5" r="4.5" fill="rgba(52, 211, 153, 0.24)" />
          <ellipse cx="0" cy="1.4" rx="2.0" ry="2.5" fill="#34d399" />
          <circle cx="-0.5" cy="0.7" r="0.7" fill="#ecfdf5" />
        </g>
      </svg>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useWinterTheme } from '@/composables/useWinterTheme'

const { showGarland } = useWinterTheme()
</script>

<style scoped>
.winter-bulb {
  animation: winter-bulb-breathe 3.4s ease-in-out infinite;
}
.winter-bulb-b {
  animation-delay: 1.1s;
}
.winter-bulb-c {
  animation-delay: 2.2s;
}

@keyframes winter-bulb-breathe {
  0%, 100% {
    opacity: 0.72;
    filter: brightness(0.96);
  }
  50% {
    opacity: 1;
    filter: brightness(1.18);
  }
}
</style>
