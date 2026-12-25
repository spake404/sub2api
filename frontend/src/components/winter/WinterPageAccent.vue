<template>
  <div
    v-if="showCardSnow"
    class="winter-page-accent pointer-events-none select-none"
    aria-hidden="true"
  >
    <!-- Distant snow-covered pine forest & hexagonal ice crystal watermark in top-right whitespace of every page -->
    <div class="winter-forest-watermark hidden sm:block">
      <svg viewBox="0 0 380 96" fill="none" class="h-full w-full">
        <!-- Floating subtle hexagonal frost stars -->
        <g class="stroke-slate-400/35 dark:stroke-sky-300/25" stroke-width="1" stroke-linecap="round">
          <g transform="translate(56, 22)">
            <line x1="0" y1="-6" x2="0" y2="6" />
            <line x1="-5.2" y1="-3" x2="5.2" y2="3" />
            <line x1="-5.2" y1="3" x2="5.2" y2="-3" />
          </g>
          <g transform="translate(152, 16) scale(0.75)">
            <line x1="0" y1="-6" x2="0" y2="6" />
            <line x1="-5.2" y1="-3" x2="5.2" y2="3" />
            <line x1="-5.2" y1="3" x2="5.2" y2="-3" />
          </g>
          <g transform="translate(248, 26) scale(1.1)">
            <line x1="0" y1="-6" x2="0" y2="6" />
            <line x1="-5.2" y1="-3" x2="5.2" y2="3" />
            <line x1="-5.2" y1="3" x2="5.2" y2="-3" />
          </g>
        </g>

        <!-- Rolling snow hills -->
        <path
          d="M28 92 Q128 72 225 84 Q306 66 376 86 L376 96 L28 96 Z"
          class="fill-slate-400/[0.08] dark:fill-sky-200/[0.06]"
        />

        <!-- Winter pine silhouettes -->
        <g class="fill-emerald-900/[0.075] dark:fill-emerald-300/[0.08]">
          <!-- Pine 1 -->
          <path d="M286 38 L273 58 L280 58 L269 75 L278 75 L268 89 L304 89 L294 75 L303 75 L292 58 L299 58 Z" />
          <!-- Pine 2 (tall) -->
          <path d="M326 20 L309 46 L318 46 L304 68 L315 68 L302 89 L350 89 L337 68 L348 68 L334 46 L343 46 Z" />
          <!-- Pine 3 -->
          <path d="M358 46 L347 64 L353 64 L344 80 L351 80 L345 89 L371 89 L365 80 L372 80 L363 64 L369 64 Z" />
        </g>

        <!-- Warm golden star atop tallest pine -->
        <circle cx="326" cy="17" r="2.3" class="fill-amber-500/45 dark:fill-amber-300/60" />
      </svg>
    </div>

    <!-- Route-specific subtle seasonal micro-badge for pages outside dashboard -->
    <div v-if="routeTag" class="mb-2 flex items-center">
      <span class="winter-route-chip inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-medium">
        <span aria-hidden="true">{{ routeTag.icon }}</span>
        <span>{{ routeTag.text }}</span>
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useWinterTheme } from '@/composables/useWinterTheme'

const route = useRoute()
const { showCardSnow } = useWinterTheme()

const routeTag = computed(() => {
  const p = route.path
  if (p === '/dashboard') return null // Dashboard has its own integrated winter greeting in EditorialWorkbench
  if (p === '/keys') return { icon: '🎄', text: '冬日季 · 密钥安全与直连调度' }
  if (p === '/connect') return { icon: '❄️', text: '冬日季 · 一键接入主流 AI 客户端' }
  if (p === '/usage') return { icon: '☃️', text: '冬日季 · Token 消耗与缓存明细' }
  if (p === '/monitor') return { icon: '🌲', text: '冬日季 · 全渠道实时健康监测' }
  if (p.startsWith('/model-overview') || p.startsWith('/model-plaza')) return { icon: '✨', text: '冬日季 · 全平台模型矩阵与费率总览' }
  if (p === '/pelican-showcase') return { icon: '🦌', text: '冬日季 · 鹈鹕测智定时生成画廊' }
  if (p === '/billing' || p === '/orders' || p === '/redeem') return { icon: '🎁', text: '圣诞季 · 账单流水与福利码兑换' }
  if (p === '/purchase') return { icon: '🎄', text: '圣诞季 · 余额充值与限时阶梯回馈' }
  if (p === '/lottery') return { icon: '🔔', text: '圣诞季 · 冬日幸运奖池火热开启' }
  if (p === '/affiliate') return { icon: '✉️', text: '冬日寄语 · 邀请好友共享返利礼遇' }
  if (p === '/profile' || p === '/security-records' || p === '/security') return { icon: '❄️', text: '冬日季 · 账户资料与安全守护' }
  if (p === '/settings/app-grants') return { icon: '🌟', text: '冬日季 · 已授权第三方应用管理' }
  return { icon: '❄️', text: 'spake404的小站 · 圣诞冬日主题季' }
})
</script>

<style>
.winter-page-accent {
  position: relative;
}

.winter-forest-watermark {
  position: absolute;
  top: -6px;
  right: 4px;
  width: 340px;
  height: 88px;
  z-index: 0;
}

.winter-route-chip {
  border: 1px solid rgba(21, 128, 61, 0.18);
  background: linear-gradient(90deg, rgba(236, 253, 245, 0.76), rgba(255, 251, 235, 0.68));
  color: #166534;
}

html.dark .winter-route-chip {
  border-color: rgba(52, 211, 153, 0.28);
  background: linear-gradient(90deg, rgba(6, 78, 59, 0.42), rgba(120, 53, 15, 0.26));
  color: #a7f3d0;
}
</style>
