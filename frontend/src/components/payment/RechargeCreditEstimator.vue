<template>
  <div class="space-y-4 border-t border-[var(--ed-border)] pt-5">
    <div class="flex items-start justify-between gap-3">
      <div>
        <h3 class="text-sm font-semibold text-[var(--ed-text)]">{{ t('editorial.payment.bonusProgressTitle') }}</h3>
        <p class="mt-0.5 text-xs text-[var(--ed-text-muted)]">{{ t('editorial.payment.bonusProgressSubtitle') }}</p>
      </div>
      <span
        v-if="bonusAmount > 0"
        class="editorial-tabular rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-medium text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300"
      >
        +${{ bonusAmount.toFixed(2) }}
      </span>
    </div>

    <div class="flex flex-col gap-4 xl:flex-row xl:items-center">
      <!-- Left: Mascot Slot + Credited Balance Pill -->
      <div class="flex items-center gap-3.5">
        <div
          class="mascot-slot relative flex h-28 w-28 shrink-0 cursor-pointer items-center justify-center rounded-2xl"
          :class="{ 'mascot-happy': isHappy }"
          data-testid="recharge-mascot-slot"
          @mouseenter="mascotHovered = true"
          @mouseleave="mascotHovered = false"
        >
          <img
            :src="mascotIdleImg"
            alt="Mascot"
            class="mascot-img absolute inset-0 h-full w-full select-none object-contain transition-opacity duration-150"
            :class="isHappy ? 'opacity-0' : 'opacity-100'"
            draggable="false"
          />
          <img
            :src="mascotHappyImg"
            alt=""
            aria-hidden="true"
            class="mascot-img absolute inset-0 h-full w-full select-none object-contain transition-opacity duration-150"
            :class="isHappy ? 'opacity-100' : 'opacity-0'"
            draggable="false"
          />
        </div>

        <div class="credit-pill min-w-[144px] rounded-2xl border px-4 py-3">
          <p class="text-[11px] font-medium text-[var(--ed-text-secondary)]">{{ t('editorial.payment.creditPreviewTitle') }}</p>
          <p class="editorial-tabular mt-1 text-2xl font-bold tracking-tight text-[var(--ed-text)]">
            ${{ creditedAmount.toFixed(2) }}
          </p>
        </div>
      </div>

      <!-- Right: Model Token & Conversation Estimator -->
      <div class="estimator-card min-w-0 flex-1 rounded-2xl border border-[var(--ed-border)] bg-[var(--ed-surface)] p-3.5">
        <div
          v-if="!activeModel"
          class="flex min-h-[124px] items-center justify-center rounded-xl border border-dashed border-[var(--ed-border-strong)] px-4 text-center text-xs text-[var(--ed-text-muted)]"
        >
          {{ t('editorial.payment.estimatorUnavailable') }}
        </div>
        <template v-else>
        <div ref="dropdownRef" class="relative">
          <button
            type="button"
            class="estimator-trigger flex w-full items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-left transition-all"
            :class="dropdownOpen ? 'estimator-trigger-open' : ''"
            :aria-expanded="dropdownOpen"
            :aria-label="t('editorial.payment.estimatorModel')"
            @click="dropdownOpen = !dropdownOpen"
          >
            <div v-if="activeModel" class="flex min-w-0 flex-wrap items-center gap-2">
              <span class="truncate text-sm font-semibold text-[var(--ed-text)]">{{ activeModel.displayName }}</span>

              <!-- Discount badge with black tooltip -->
              <span
                v-if="activeModel.discountLabel"
                class="group/tip relative inline-flex cursor-default items-center rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300"
                @click.stop
              >
                {{ activeModel.discountLabel }}
                <span class="estimator-tooltip pointer-events-none invisible absolute bottom-full left-1/2 z-40 mb-2.5 -translate-x-1/2 whitespace-nowrap rounded-xl bg-[#111318] px-3 py-2 text-xs font-medium text-white opacity-0 shadow-lg transition-all duration-150 group-hover/tip:visible group-hover/tip:opacity-100">
                  {{ t('editorial.payment.discountTooltip') }}
                </span>
              </span>

              <!-- Rate badge with black tooltip -->
              <span
                class="group/tip editorial-tabular relative inline-flex cursor-default items-center rounded-full bg-[var(--ed-surface-muted)] px-2 py-0.5 text-[11px] font-medium text-[var(--ed-text-secondary)]"
                @click.stop
              >
                ×{{ activeModel.rate }}
                <span class="estimator-tooltip pointer-events-none invisible absolute bottom-full left-1/2 z-40 mb-2.5 w-max max-w-[230px] -translate-x-1/2 whitespace-normal rounded-xl bg-[#111318] px-3 py-2 text-left text-xs font-medium leading-relaxed text-white opacity-0 shadow-lg transition-all duration-150 group-hover/tip:visible group-hover/tip:opacity-100">
                  {{ t('editorial.payment.rateTooltip', { rate: activeModel.rate }) }}
                </span>
              </span>
            </div>

            <Icon
              name="chevronDown"
              size="xs"
              class="shrink-0 text-[var(--ed-text-muted)] transition-transform duration-200"
              :class="{ 'rotate-180': dropdownOpen }"
            />
          </button>

          <transition name="estimator-menu">
            <div
              v-if="dropdownOpen"
              class="estimator-dropdown absolute left-0 right-0 top-full z-30 mt-2 max-h-72 overflow-y-auto rounded-2xl border border-[var(--ed-border-strong)] bg-[var(--ed-surface)] p-1.5 shadow-xl"
              role="listbox"
            >
              <button
                v-for="item in estimatorModels"
                :key="item.key"
                type="button"
                role="option"
                :aria-selected="item.key === selectedModelKey"
                class="flex w-full flex-col gap-0.5 rounded-xl px-3 py-2.5 text-left transition-colors"
                :class="item.key === selectedModelKey ? 'estimator-option-active' : 'estimator-option-idle'"
                @click="selectModel(item.key)"
              >
                <div class="flex flex-wrap items-center gap-2">
                  <span class="text-sm font-semibold text-[var(--ed-text)]">{{ item.displayName }}</span>
                  <span
                    v-if="item.discountLabel"
                    class="rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300"
                  >
                    {{ item.discountLabel }}
                  </span>
                  <span class="editorial-tabular rounded-full bg-[var(--ed-surface-muted)] px-2 py-0.5 text-[11px] font-medium text-[var(--ed-text-secondary)]">
                    ×{{ item.rate }}
                  </span>
                </div>
                <span class="truncate text-xs text-[var(--ed-text-muted)]">
                  {{ item.modelId }} · {{ item.platform }} · {{ item.groupName }}
                </span>
              </button>
            </div>
          </transition>
        </div>

        <div class="mt-3 grid grid-cols-3 gap-2 text-center">
          <div class="rounded-xl bg-[var(--ed-surface-subtle)] px-2 py-2.5">
            <p class="editorial-tabular text-base font-bold text-[var(--ed-ink)]">{{ formatCompact(estimatedInputTokens) }}</p>
            <p class="mt-0.5 text-[10px] text-[var(--ed-text-muted)]">{{ t('editorial.payment.inputTokens') }}</p>
          </div>
          <div class="rounded-xl bg-[var(--ed-surface-subtle)] px-2 py-2.5">
            <p class="editorial-tabular text-base font-bold text-[var(--ed-ink)]">{{ formatCompact(estimatedOutputTokens) }}</p>
            <p class="mt-0.5 text-[10px] text-[var(--ed-text-muted)]">{{ t('editorial.payment.outputTokens') }}</p>
          </div>
          <div class="rounded-xl bg-[var(--ed-surface-subtle)] px-2 py-2.5">
            <p class="editorial-tabular text-base font-bold text-[var(--ed-ink)]">{{ formatCompact(estimatedTurns) }}</p>
            <p class="mt-0.5 text-[10px] text-[var(--ed-text-muted)]">{{ t('editorial.payment.conversations') }}</p>
          </div>
        </div>

        <p class="mt-2.5 border-t border-dashed border-[var(--ed-border)] pt-2 text-[10px] leading-relaxed text-[var(--ed-text-muted)]">
          {{ t('editorial.payment.estimatorFootnote') }}
        </p>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { getModelPlaza } from '@/api/modelPlaza'
import mascotIdleImg from '@/assets/images/recharge-mascot-idle.png'
import mascotHappyImg from '@/assets/images/recharge-mascot-happy.png'

interface EstimatorModel {
  key: string
  displayName: string
  modelId: string
  platform: string
  groupName: string
  rate: number
  discountLabel: string
  inputPer1M: number
  outputPer1M: number
}

const props = withDefaults(defineProps<{
  creditedAmount: number
  bonusAmount?: number
  excited?: boolean
}>(), {
  bonusAmount: 0,
  excited: false
})

const { t } = useI18n()
const mascotHovered = ref(false)
const dropdownOpen = ref(false)
const dropdownRef = ref<HTMLElement | null>(null)
const isHappy = computed(() => props.excited || mascotHovered.value)

const fallbackModels: EstimatorModel[] = [
  { key: 'gpt-6.2-astra', displayName: 'GPT-6.2 Astra', modelId: 'gpt-6.2-astra', platform: 'openai', groupName: 'OpenAI', rate: 0.35, discountLabel: '-65%', inputPer1M: 0.6125, outputPer1M: 2.45 },
  { key: 'gpt-6.2-sol', displayName: 'GPT-6.2 Sol', modelId: 'gpt-6.2-sol', platform: 'openai', groupName: 'OpenAI', rate: 0.35, discountLabel: '-65%', inputPer1M: 0.875, outputPer1M: 3.5 },
  { key: 'gemini-4-neon', displayName: 'Gemini 4 Neon', modelId: 'gemini-4-neon', platform: 'gemini', groupName: 'Gemini', rate: 0.6, discountLabel: '-40%', inputPer1M: 0.75, outputPer1M: 6.0 },
  { key: 'claude-4.5-sonnet', displayName: 'Claude 4.5 Sonnet', modelId: 'claude-4.5-sonnet', platform: 'anthropic', groupName: 'Claude', rate: 0.8, discountLabel: '-20%', inputPer1M: 2.4, outputPer1M: 12.0 },
  { key: 'deepseek-reasoner', displayName: 'DeepSeek R1', modelId: 'deepseek-reasoner', platform: 'deepseek', groupName: 'DeepSeek', rate: 0.5, discountLabel: '-50%', inputPer1M: 0.275, outputPer1M: 1.095 }
]

const estimatorModels = ref<EstimatorModel[]>(fallbackModels)
const selectedModelKey = ref<string>(fallbackModels[0].key)

const activeModel = computed(
  () => estimatorModels.value.find((item) => item.key === selectedModelKey.value) ?? estimatorModels.value[0]
)

const estimatedTurns = computed(() => {
  const budget = Math.max(0, props.creditedAmount)
  const model = activeModel.value
  if (!budget || !model) return 0
  const costPerTurn = (4000 / 1_000_000) * model.inputPer1M + (1000 / 1_000_000) * model.outputPer1M
  if (costPerTurn <= 0) return 0
  return Math.floor(budget / costPerTurn)
})

const estimatedInputTokens = computed(() => estimatedTurns.value * 4000)
const estimatedOutputTokens = computed(() => estimatedTurns.value * 1000)

function formatCompact(value: number): string {
  if (value <= 0) return '0'
  if (value >= 1_000_000) return `${+(value / 1_000_000).toFixed(1)}M`
  if (value >= 1_000) return `${+(value / 1_000).toFixed(1)}K`
  return value.toLocaleString('en-US')
}

function formatDisplayName(modelId: string): string {
  return modelId
    .replace(/^gpt-/i, 'GPT-')
    .split('-')
    .map((part, idx) => (idx === 0 && part.startsWith('GPT') ? part : part.charAt(0).toUpperCase() + part.slice(1)))
    .join(' ')
    .replace('GPT ', 'GPT-')
}

function selectModel(key: string) {
  selectedModelKey.value = key
  dropdownOpen.value = false
}

function handleOutsideClick(event: MouseEvent) {
  if (dropdownRef.value && !dropdownRef.value.contains(event.target as Node)) {
    dropdownOpen.value = false
  }
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && dropdownOpen.value) {
    dropdownOpen.value = false
  }
}

onMounted(async () => {
  document.addEventListener('click', handleOutsideClick)
  window.addEventListener('keydown', handleKeydown)
  try {
    const plaza = await getModelPlaza()
    const groups = plaza.groups ?? []
    const loaded: EstimatorModel[] = []
    for (const group of groups) {
      if (group.subscription_type === 'subscription') continue
      const rate = group.user_rate_multiplier ?? group.rate_multiplier ?? 1
      for (const model of group.models ?? []) {
        const rawIn = model.pricing?.input_price ?? model.official_pricing?.input_price
        const rawOut = model.pricing?.output_price ?? model.official_pricing?.output_price
        if (typeof rawIn === 'number' && typeof rawOut === 'number' && rawIn > 0 && rawOut > 0) {
          const discountPct = rate < 1 ? Math.round((1 - rate) * 100) : 0
          loaded.push({
            key: `${group.id}:${model.name}`,
            displayName: formatDisplayName(model.name),
            modelId: model.name,
            platform: model.platform || group.platform || '',
            groupName: group.name,
            rate,
            discountLabel: discountPct > 0 ? `-${discountPct}%` : '',
            inputPer1M: rawIn * 1_000_000 * rate,
            outputPer1M: rawOut * 1_000_000 * rate
          })
        }
      }
    }
    if (loaded.length > 0) {
      estimatorModels.value = loaded.slice(0, 12)
      selectedModelKey.value = estimatorModels.value[0].key
    } else if (groups.length > 0) {
      estimatorModels.value = []
      selectedModelKey.value = ''
    }
  } catch {
    // Keep fallback models when model plaza is disabled or unavailable.
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('click', handleOutsideClick)
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<style scoped>
.mascot-slot {
  transform-origin: center bottom;
  transition: transform 240ms cubic-bezier(0.22, 1, 0.36, 1);
}
.mascot-happy {
  animation:
    mascot-jelly 420ms cubic-bezier(0.22, 1, 0.36, 1),
    mascot-wiggle 1.6s ease-in-out 420ms infinite;
}
@keyframes mascot-jelly {
  0% { transform: scale(1, 1) translateY(0) rotate(0deg); }
  25% { transform: scale(1.09, 0.91) translateY(2px) rotate(-2deg); }
  55% { transform: scale(0.95, 1.07) translateY(-6px) rotate(3deg); }
  80% { transform: scale(1.04, 0.97) translateY(-2px) rotate(-1deg); }
  100% { transform: scale(1.03) translateY(-2px) rotate(0deg); }
}
@keyframes mascot-wiggle {
  0%, 50%, 100% { transform: scale(1.03) translateY(-2px) rotate(0deg); }
  25% { transform: scale(1.045) translateY(-4.5px) rotate(-2.5deg); }
  75% { transform: scale(1.045) translateY(-4.5px) rotate(2.5deg); }
}
.estimator-trigger {
  border-color: var(--ed-border-strong);
  background: var(--ed-surface);
}
.estimator-trigger:hover {
  border-color: var(--ed-ink);
}
.estimator-trigger-open {
  border-color: var(--ed-ink);
  box-shadow: 0 0 0 3px var(--ed-ink-soft);
}
.estimator-option-idle:hover {
  background: var(--ed-surface-subtle);
}
.estimator-option-active {
  background: rgba(71, 91, 116, 0.12);
}
:global(.dark) .estimator-option-active {
  background: rgba(100, 124, 153, 0.22);
}
.estimator-tooltip::after {
  content: '';
  position: absolute;
  top: 100%;
  left: 50%;
  transform: translateX(-50%);
  border: 6px solid transparent;
  border-top-color: #111318;
}
.estimator-menu-enter-active,
.estimator-menu-leave-active {
  transition: opacity 150ms ease, transform 150ms cubic-bezier(0.22, 1, 0.36, 1);
}
.estimator-menu-enter-from,
.estimator-menu-leave-to {
  opacity: 0;
  transform: translateY(-6px) scale(0.98);
}
.credit-pill {
  background: linear-gradient(135deg, rgba(110, 124, 153, 0.12), rgba(148, 134, 168, 0.1));
  border-color: var(--ed-border);
}
:global(.dark) .credit-pill {
  background: linear-gradient(135deg, rgba(110, 124, 153, 0.2), rgba(148, 134, 168, 0.16));
}
</style>
