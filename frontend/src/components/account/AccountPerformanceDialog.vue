<template>
  <BaseDialog :show="true" :title="t('accountPerformance.title') + ' · ' + accountName" width="wide" @close="emit('close')">
    <div class="space-y-4">
      <p v-if="loading">{{ t('accountPerformance.loading') }}</p>
      <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
      <template v-if="metrics">
        <AccountPerformanceCell :metrics="metrics" :can-configure="false" :notice-user-id="noticeUserId" :upstream-error-threshold="upstreamErrorThreshold" />
        <p class="text-xs text-gray-500">{{ t('accountPerformance.samples',{tps:metrics.tps_samples,ttft:metrics.ttft_samples,quality:metrics.quality_samples}) }}</p>
        <p v-if="metrics.paused" class="text-sm text-amber-600">{{ t('accountPerformance.reason',{reason:metrics.reason}) }}</p>
        <label class="flex items-center gap-2 text-sm"><input v-model="config.enabled" type="checkbox" data-testid="monitor-enabled">{{ t('accountPerformance.enabled') }}</label>
        <label class="flex items-center justify-between gap-2 text-sm">{{ t('accountPerformance.guardSamples') }}<input v-model.number="guardSamples" type="number" min="2" max="10000" class="input w-24" data-testid="guard-samples"></label>
        <p class="text-xs text-gray-500">{{ t('accountPerformance.sampleScope') }}</p>
        <table class="w-full text-left text-sm">
          <thead><tr><th></th><th>{{ t('accountPerformance.min') }}</th><th>{{ t('accountPerformance.max') }}</th></tr></thead>
          <tbody><tr v-for="metric in metricKeys" :key="metric" :data-threshold="metric">
            <th class="py-2 pr-2"><span class="inline-flex items-center gap-1">
              {{ thresholdLabel(metric) }} {{ metric==='ttft' ? '(' + t('accountPerformance.ms') + ')' : isPercentageMetric(metric)?'(%)':'' }}
              <NewFeatureBadge v-if="metric==='upstream_error' && noticeUserId != null" :notice-id="NEW_FEATURE_NOTICES.accountUpstreamHTTPErrorThreshold" :user-id="noticeUserId" compact />
            </span>
              <span v-if="metric !== 'degradation'" :data-testid="metric+'-samples'" class="block text-xs font-normal text-gray-500">{{ sampleStatus(metric) }}</span>
            </th>
            <td v-for="bound in bounds" :key="bound" class="p-1"><input v-model="fields[metric][bound]" type="number" min="0" :max="isPercentageMetric(metric)?100:1000000000" step="any" :aria-label="thresholdLabel(metric)+' '+t('accountPerformance.'+bound)" :placeholder="t('accountPerformance.noBound')" class="input w-full min-w-0" :data-testid="metric+'-'+bound"></td>
          </tr></tbody>
        </table>
        <fieldset class="space-y-3 rounded-xl border border-gray-200 p-3 text-sm dark:border-dark-600">
          <label class="flex flex-wrap items-center justify-between gap-2">{{ t('accountPerformance.guardMode') }}
            <select v-model="guardMode" class="input w-auto" data-testid="guard-mode">
              <option value="local">{{ t('accountPerformance.mode_local') }}</option>
              <option value="observe">{{ t('accountPerformance.mode_observe') }}</option>
              <option value="active">{{ t('accountPerformance.mode_active') }}</option>
            </select>
          </label>
          <template v-if="guardMode !== 'local'">
            <div class="grid gap-3 sm:grid-cols-2">
              <label>{{ t('accountPerformance.guardWindow') }}<input v-model.number="guardWindow" type="number" min="1" max="60" class="input mt-1" data-testid="guard-window"></label>
            </div>
            <label class="flex items-center gap-2"><input v-model="streams" type="checkbox">{{ t('accountPerformance.guardStream') }}</label>
            <label class="flex items-center gap-2"><input v-model="excludeRejected" type="checkbox">{{ t('accountPerformance.guardExclude') }}</label>
            <p class="text-xs text-gray-500">{{ t('accountPerformance.guardHint') }}</p>
            <p v-if="metrics.shared_error" class="text-xs" data-testid="shared-evidence">
              {{ t('accountPerformance.guardCounts', metrics.shared_error) }} · {{ !metrics.shared_error.ready ? t('accountPerformance.guardGap') : metrics.shared_error.total < (performanceMinimumSamples(metrics.config)) ? t('accountPerformance.guardWaiting') : (metrics.shared_error.failures * 100 / metrics.shared_error.total).toFixed(2) + '%' }}
            </p>
            <p v-else class="text-xs text-gray-500">{{ t('accountPerformance.uncollected') }}</p>
          </template>
        </fieldset>
        <label class="flex items-center gap-2 text-sm"><input v-model="manual" type="checkbox" data-testid="manual-release">{{ t('accountPerformance.guardManual') }}</label>
        <label v-if="!manual" class="flex items-center gap-3 text-sm">
          <span>{{ t('accountPerformance.pauseMinutes') }}</span>
          <input v-model="pauseMinutes" type="number" min="1" max="1440" step="1" class="input w-24" data-testid="pause-minutes" :aria-label="t('accountPerformance.pauseMinutes')">
          <span>{{ t('accountPerformance.minutesUnit') }}</span>
        </label>
        <p v-if="!manual" class="text-xs text-gray-500">{{ t('accountPerformance.timedResumeNote') }}</p>
        <p v-if="metrics.paused && metrics.resume_at" class="text-sm text-amber-600" data-testid="resume-at">{{ t('accountPerformance.resumeAt', { time: new Date(metrics.resume_at).toLocaleString() }) }} <span v-if="remaining" role="timer" class="tabular-nums" data-testid="resume-countdown">{{ remaining }}</span></p>
        <p v-if="metrics.statistics_since" class="text-xs text-gray-500" data-testid="statistics-since">{{ t('accountPerformance.statisticsSince', { time: new Date(metrics.statistics_since).toLocaleString() }) }}</p>
        <p class="text-xs text-gray-500">{{ t('accountPerformance.semantics', { minutes: windowMinutes }) }}</p>
        <p class="text-xs text-gray-500">{{ t('accountPerformance.qualityNote') }}</p>
        <p class="text-xs text-gray-500" data-testid="upstream-threshold-samples">{{ t('accountPerformance.upstreamThresholdSamples', { failures: metrics.upstream_error?.failures ?? '—', total: metrics.upstream_error?.total ?? '—' }) }}</p>
        <p v-if="guardMode !== 'active'" class="text-xs text-gray-500" data-testid="upstream-threshold-note">{{ t('accountPerformance.upstreamThresholdNote', { minutes: windowMinutes }) }}</p>
        <p class="rounded-lg bg-amber-50 p-3 text-xs text-amber-800 dark:bg-amber-900/20 dark:text-amber-200">{{ t('accountPerformance.latchNote') }}</p>
        <h4 class="text-sm font-semibold">{{ t('accountPerformance.audit') }}</h4>
        <p v-if="auditError" class="text-xs text-red-600">{{ t('accountPerformance.auditUnavailable') }}</p>
        <p v-else-if="!events.length" class="text-xs text-gray-500">{{ t('accountPerformance.noEvents') }}</p>
        <ul v-else class="max-h-32 overflow-auto text-xs text-gray-500"><li v-for="event in events" :key="event.id">{{ event.created_at }} · {{ t('accountPerformance.'+event.action+'Event') }} · r{{ event.revision }} / #{{ event.pause_generation }}</li></ul>
      </template>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="busy||loading" @click="reload">{{ t('accountPerformance.refresh') }}</button>
      <button v-if="metrics?.paused" type="button" class="btn btn-secondary" :disabled="busy||loading" data-testid="performance-release" @click="release">{{ t('accountPerformance.release') }}</button>
      <button type="button" class="btn btn-primary" :disabled="busy||loading||!metrics" data-testid="performance-save" @click="save">{{ t('accountPerformance.save') }}</button>
    </template>
  </BaseDialog>
</template>
<script setup lang="ts">
import { computed, onMounted, ref, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { emptyPerformanceConfig, performanceMinimumSamples, performanceWindowMinutes, type AccountPerformance, type PerformanceConfig, type PerformanceEvent } from '@/types/accountPerformance'
import BaseDialog from '@/components/common/BaseDialog.vue'
import NewFeatureBadge from '@/components/common/NewFeatureBadge.vue'
import { NEW_FEATURE_NOTICES } from '@/constants/newFeatureNotices'
import AccountPerformanceCell from './AccountPerformanceCell.vue'
const props=defineProps<{accountId:number;accountName:string;noticeUserId?:number|null;upstreamErrorThreshold?:number|null}>()
const emit=defineEmits<{close:[];updated:[]}>()
const {t}=useI18n()
const metrics=ref<AccountPerformance|null>(null),events=ref<PerformanceEvent[]>([])
const clock = ref(Date.now())
watch(() => metrics.value?.paused && metrics.value.resume_at, (at, _, onCleanup) => {
 if (!at) return
 const deadline = Date.parse(at)
 clock.value = Date.now()
 if (!(deadline > clock.value)) return
 const timer = window.setInterval(() => {
  clock.value = Date.now()
  if (clock.value >= deadline) window.clearInterval(timer)
 }, 1000)
 onCleanup(() => window.clearInterval(timer))
})
const remaining = computed(() => {
 const seconds = Math.ceil((Date.parse(metrics.value?.resume_at ?? '') - clock.value) / 1000)
 if (!(seconds > 0)) return ''
 return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
  .map(n => String(n).padStart(2, '0')).join(':')
})
const windowMinutes = computed(() => performanceWindowMinutes(metrics.value ?? undefined))
const config=ref<PerformanceConfig>(emptyPerformanceConfig())
const pauseMinutes=ref<string|number>(5)
const guardMode=ref<'local'|'active'|'observe'>('local')
const guardWindow=ref(5),guardSamples=ref(20),streams=ref(true),excludeRejected=ref(true),manual=ref(false)
const loading=ref(false),busy=ref(false),error=ref(''),auditError=ref(false)
const metricKeys=['tps','degradation','ttft','upstream_error'] as const,bounds=['min','max'] as const
const fields=reactive<Record<typeof metricKeys[number],Record<typeof bounds[number],string|number>>>({tps:{min:'',max:''},degradation:{min:'',max:''},ttft:{min:'',max:''},upstream_error:{min:'',max:''}})
const thresholdLabel = (metric: typeof metricKeys[number]) => {
 const key = metric === 'degradation' || metric === 'ttft' ? `${metric}Threshold` : metric
 return t(`accountPerformance.${key}`, {minutes: windowMinutes.value})
}
const isPercentageMetric=(metric:typeof metricKeys[number])=>metric==='degradation'||metric==='upstream_error'
function sampleStatus(metric: 'ttft' | 'tps' | 'upstream_error') {
 const m = metrics.value
 if (!m) return ''
 const shared = metric === 'upstream_error' && guardMode.value === 'active'
 if (shared && !m.shared_error?.ready) return t('accountPerformance.guardGap')
 if (metric !== 'upstream_error' && (m.statistics_status === 'pending' || m.statistics_status === 'unavailable')) {
  return t(m.statistics_status === 'pending' ? 'accountPerformance.preparing' : 'accountPerformance.unavailable')
 }
 const count = metric === 'ttft' ? m.ttft_samples : metric === 'tps' ? m.tps_samples
  : shared ? m.shared_error?.total : m.upstream_error?.total
 if (count == null) return t('accountPerformance.uncollected')
 const minimum = guardSamples.value
 if (!Number.isInteger(minimum) || minimum < 2 || minimum > 10000) return ''
 return `${count}/${minimum} · ${t(count < minimum ? 'accountPerformance.guardWaiting' : 'accountPerformance.samplesReady')}`
}
async function reload(){
 loading.value=true;error.value=''
 try{
  const data=await adminAPI.accounts.getPerformance([props.accountId]);const m=data[props.accountId]
  if(!m)throw new Error('missing account metrics')
  metrics.value=m;config.value={...emptyPerformanceConfig(),...m.config}
  pauseMinutes.value=m.config.pause_minutes || 5
  manual.value=!m.config.pause_minutes && (m.config.enabled || m.config.pause_minutes === 0)
  const guard=m.config.shared_guard
  guardMode.value=guard?.mode ?? (m.revision === 0 ? 'active' : 'local')
  guardWindow.value=guard?.window_minutes ?? 5
  guardSamples.value=performanceMinimumSamples(m.config)
  streams.value=!guard?.http_only
  excludeRejected.value=!guard?.count_rejected
  for(const key of metricKeys)for(const bound of bounds)fields[key][bound]=m.config[key]?.[bound]??''
  auditError.value=false
  try{events.value=await adminAPI.accounts.getPerformanceEvents(props.accountId)}catch{auditError.value=true}
 }catch{metrics.value=null;error.value=t('accountPerformance.unavailable')}finally{loading.value=false}
}
async function save(){
 const next=emptyPerformanceConfig();next.enabled=config.value.enabled
 const duration=Number(pauseMinutes.value)
 if(!manual.value && (!Number.isInteger(duration)||duration<1||duration>1440)){error.value=t('accountPerformance.pauseMinutesInvalid');return}
 next.pause_minutes=manual.value ? 0 : duration
 if(!Number.isInteger(guardSamples.value)||guardSamples.value<2||guardSamples.value>10000){error.value=t('accountPerformance.samplesInvalid');return}
 next.min_samples=guardSamples.value
 if(guardMode.value !== 'local'){
  if(!Number.isInteger(guardWindow.value)||guardWindow.value<1||guardWindow.value>60){error.value=t('accountPerformance.guardInvalid');return}
  next.shared_guard={mode:guardMode.value,window_minutes:guardWindow.value,min_samples:guardSamples.value,http_only:!streams.value,count_rejected:!excludeRejected.value}
 }
 for(const key of metricKeys){
  for(const bound of bounds){const raw=fields[key][bound];next[key][bound]=raw===''?null:Number(raw)}
  const {min,max}=next[key]
  if([min,max].some(n=>n!==null&&(!Number.isFinite(n)||n<0||n>(isPercentageMetric(key)?100:1e9)))||(min!==null&&max!==null&&min>max)){error.value=t('accountPerformance.invalid');return}
 }
 if(!metrics.value)return
 busy.value=true;error.value=''
 try{await adminAPI.accounts.savePerformance(props.accountId,next,metrics.value.revision);emit('updated');await reload()}catch{error.value=t('accountPerformance.failed')}finally{busy.value=false}
}
async function release(){
 if(!metrics.value)return
 busy.value=true;error.value=''
 try{await adminAPI.accounts.releasePerformance(props.accountId,metrics.value.revision,metrics.value.pause_generation);emit('updated');await reload()}catch{error.value=t('accountPerformance.failed')}finally{busy.value=false}
}
onMounted(reload)
</script>
