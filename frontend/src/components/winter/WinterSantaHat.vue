<template>
  <span
    v-if="showHatsAndBadges"
    class="winter-santa-hat pointer-events-none select-none"
    :class="sizeClass"
    aria-hidden="true"
  >
    <svg viewBox="0 0 64 54" fill="none" xmlns="http://www.w3.org/2000/svg" class="h-full w-full drop-shadow-[0_2px_4px_rgba(15,23,42,0.26)]">
      <defs>
        <linearGradient id="santaHatVelvet" x1="14" y1="8" x2="48" y2="38" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stop-color="#ff4769" />
          <stop offset="48%" stop-color="#dc1d3f" />
          <stop offset="100%" stop-color="#8f1029" />
        </linearGradient>
        <linearGradient id="santaHatFold" x1="8" y1="12" x2="30" y2="28" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stop-color="#f43f5e" />
          <stop offset="100%" stop-color="#9f1239" />
        </linearGradient>
        <linearGradient id="santaHatFur" x1="14" y1="28" x2="54" y2="43" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stop-color="#ffffff" />
          <stop offset="68%" stop-color="#f8f5ef" />
          <stop offset="100%" stop-color="#ddd6cb" />
        </linearGradient>
        <radialGradient id="santaHatPom" cx="35%" cy="32%" r="68%">
          <stop offset="0%" stop-color="#ffffff" />
          <stop offset="65%" stop-color="#f5f2eb" />
          <stop offset="100%" stop-color="#d5cec2" />
        </radialGradient>
      </defs>

      <!-- Drooping tip behind cone -->
      <path
        d="M27 11C18 10 10 15 7.5 24.5C11.5 22.5 16.5 21.8 22 23.2L27 11Z"
        fill="url(#santaHatFold)"
      />

      <!-- Main sculpted 3D velvet cone -->
      <path
        d="M17 33C20 19.5 27.5 10.5 36.5 11.2C44.5 11.8 49.5 21.5 52.5 35.5L17 33Z"
        fill="url(#santaHatVelvet)"
      />

      <!-- Soft specular highlight on velvet -->
      <path
        d="M25 27.5C27.5 19.5 32.2 14.5 36.8 14.8"
        stroke="rgba(255,255,255,0.34)"
        stroke-width="2.4"
        stroke-linecap="round"
      />

      <!-- Plush curved snow-white fur brim -->
      <path
        d="M13.5 33.8C13.8 29.8 18.2 28.2 24.5 28.7L49.5 31.2C54.8 31.8 57.5 34.8 56.6 38.6C55.8 42.1 51.8 43.4 46.8 42.6L19.5 39.6C15.1 39.1 13.2 36.9 13.5 33.8Z"
        fill="url(#santaHatFur)"
      />
      <path
        d="M17.5 32.8C26 31.8 39 33.1 52 35.4"
        stroke="rgba(255,255,255,0.85)"
        stroke-width="1.5"
        stroke-linecap="round"
      />

      <!-- Fluffy swaying pom-pom -->
      <g class="winter-hat-pom">
        <circle cx="7.5" cy="26.5" r="6.2" fill="url(#santaHatPom)" />
        <circle cx="5.6" cy="24.6" r="1.8" fill="rgba(255,255,255,0.9)" />
      </g>
    </svg>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useWinterTheme } from '@/composables/useWinterTheme'

const props = withDefaults(
  defineProps<{
    size?: 'sm' | 'md' | 'lg'
  }>(),
  {
    size: 'md',
  }
)

const { showHatsAndBadges } = useWinterTheme()

const sizeClass = computed(() => {
  if (props.size === 'lg') return 'winter-santa-hat-lg'
  if (props.size === 'sm') return 'winter-santa-hat-sm'
  return 'winter-santa-hat-md'
})
</script>

<style scoped>
.winter-santa-hat {
  position: absolute;
  z-index: 20;
  left: 50%;
  transform-origin: 55% 75%;
}

.winter-santa-hat-md {
  top: -15px;
  width: 34px;
  height: 29px;
  transform: translateX(-54%);
}

.winter-santa-hat-lg {
  top: -17px;
  width: 38px;
  height: 33px;
  transform: translateX(-54%);
}

.winter-santa-hat-sm {
  top: -12px;
  width: 26px;
  height: 22px;
  transform: translateX(-54%);
}

.winter-hat-pom {
  transform-origin: 8px 24px;
  animation: winter-pom-sway 4.2s ease-in-out infinite;
}

@keyframes winter-pom-sway {
  0%, 100% {
    transform: rotate(0deg) translateY(0);
  }
  50% {
    transform: rotate(5deg) translateY(0.8px);
  }
}
</style>
