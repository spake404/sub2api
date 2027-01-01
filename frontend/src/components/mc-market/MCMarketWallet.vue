<template>
  <section
    class="my-4 rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-800"
    aria-label="MC Market 钱包"
    :aria-busy="loading"
  >
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-sm font-semibold text-gray-900 dark:text-white">MC Market 购模钱包</h2>
      <button type="button" class="btn btn-secondary text-xs" :disabled="loading" @click="refresh">
        {{ loading ? '查询中…' : wallet || failed ? '刷新可购本金' : '查看可购本金' }}
      </button>
    </div>
    <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-dark-300">
      购买模型只能使用本人已完成充值的剩余实付本金。赠金、补偿、返利、分成和未核实来源的余额均不可购模。
    </p>
    <div aria-live="polite">
      <p v-if="failed" class="mt-2 text-sm text-amber-700 dark:text-amber-300">
        暂时无法核实可购本金，请稍后重试。
      </p>
      <template v-else-if="wallet">
        <dl class="mt-4 grid gap-4 text-sm sm:grid-cols-3">
          <div>
            <dt class="text-gray-500 dark:text-dark-300">总余额</dt>
            <dd class="mt-1 break-all font-mono tabular-nums">{{ amount(wallet.total_balance) }}</dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-dark-300">商城可购实付本金</dt>
            <dd class="mt-1 break-all font-mono font-semibold tabular-nums text-emerald-700 dark:text-emerald-300">
              {{ amount(wallet.purchasable_balance) }}
            </dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-dark-300">当前不可购部分</dt>
            <dd class="mt-1 break-all font-mono tabular-nums">{{ amount(wallet.non_purchasable_balance) }}</dd>
          </div>
        </dl>
        <p class="mt-3 text-xs text-gray-500 dark:text-dark-300">
          待结算消费 {{ amount(wallet.pending_spend_usd) }} 已纳入核算。实际可购金额以下单时为准。
        </p>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { apiClient } from '@/api/client'

interface Wallet {
  total_balance: string
  purchasable_balance: string
  non_purchasable_balance: string
  pending_spend_usd: string
}

const wallet = ref<Wallet>()
const loading = ref(false)
const failed = ref(false)

// 保留八位原子精度，避免将不足一分钱的差额显示为可用。
function amount(raw: string) {
  return '$' + raw.replace(/(\.\d{2}\d*?)0+$/, '$1')
}

async function refresh() {
  if (loading.value) return
  loading.value = true
  failed.value = false
  wallet.value = undefined
  try {
    const { data } = await apiClient.get<Wallet>('/mc-market/wallet')
    if (!data?.purchasable_balance) throw new Error('缺少可购本金')
    wallet.value = data
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
</script>
