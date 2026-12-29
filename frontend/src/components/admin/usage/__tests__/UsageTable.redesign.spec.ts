import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import UsageTable from '../UsageTable.vue'
import zhDashboard from '@/i18n/locales/zh/dashboard'
import zhAdminResources from '@/i18n/locales/zh/admin/resources'
import zhCommon from '@/i18n/locales/zh/common'
import type { AdminUsageLog } from '@/types'

const appStoreMock = {
  showSuccess: vi.fn(),
  showError: vi.fn(),
  cachedPublicSettings: {
    usage_show_cache_rate: true,
    usage_show_cache_rate_to_users: true,
    usage_show_long_context_badge: true,
  },
}

vi.mock('@/stores/app', () => ({ useAppStore: () => appStoreMock }))
vi.mock('@/utils/ipGeoLookup', () => ({
  getEntry: vi.fn(() => ({ status: 'idle' as const })),
  fetchOne: vi.fn(),
  fetchBatch: vi.fn(),
}))

const wrappers: ReturnType<typeof mount>[] = []

function setWidth(width: number) {
  Object.defineProperty(window, 'innerWidth', { value: width, configurable: true })
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    configurable: true,
    value: (query: string) => ({
      matches: query.includes('min-width: 768px') ? width >= 768 : false,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }),
  })
  window.dispatchEvent(new Event('resize'))
}

function makeI18n() {
  return createI18n({
    legacy: false,
    locale: 'zh',
    messages: {
      zh: {
        usage: zhDashboard.usage,
        admin: { usage: zhAdminResources.usage },
        common: zhCommon.common,
        keys: { copied: '已复制', copyToClipboard: '复制' },
        empty: { noData: '暂无数据' },
      },
    },
  })
}

const sampleRow: AdminUsageLog = {
  id: 9018,
  user_id: 1042,
  api_key_id: 301,
  account_id: 51,
  request_id: 'req_demo_9f8a21c40e1b',
  upstream_request_id: 'up_resp_7b2d904a1f',
  model: 'gpt-5.4-super-long-model-name-20261229',
  upstream_model: 'gpt-5.4-internal-route',
  upstream_response_model: 'gpt-5.4-2026-11-12',
  upstream_model_mismatch: false,
  reasoning_effort: 'xhigh',
  upstream_reasoning_effort: 'high',
  inbound_endpoint: '/v1/responses',
  upstream_endpoint: '/v1/internal/responses',
  group_id: 11,
  subscription_id: null,
  input_tokens: 474,
  output_tokens: 145,
  cache_read_tokens: 77400,
  cache_creation_tokens: 0,
  cache_creation_5m_tokens: 0,
  cache_creation_1h_tokens: 0,
  input_cost: 0.001422,
  output_cost: 0.002175,
  cache_read_cost: 0.02322,
  cache_creation_cost: 0,
  total_cost: 0.026817,
  actual_cost: 0.001207,
  rate_multiplier: 0.045,
  account_rate_multiplier: 1,
  long_context_billing_applied: false,
  billing_type: 0,
  billing_mode: 'token',
  request_type: 'stream',
  stream: true,
  native_compaction_v2: false,
  duration_ms: 3820,
  first_token_ms: 675,
  queue_wait_ms: 208,
  queue_timing: {
    request_body_bytes: 292997,
    request_body_read_ms: 14,
    status: 'measured',
    source: 'gateway',
    scope: 'full',
    queue_clamped: false,
    server_first_token_ms: 1980,
    server_duration_ms: 3820,
    forward_first_token_ms: 675,
    forward_duration_ms: 3612,
  },
  image_count: 0,
  image_size: null,
  image_input_size: null,
  image_output_size: null,
  image_size_source: null,
  image_size_breakdown: null,
  image_input_tokens: 0,
  image_input_cost: 0,
  image_output_tokens: 0,
  image_output_cost: 0,
  user_agent: 'codex_cli_rs/0.18.4',
  ip_address: '198.51.100.42',
  cache_ttl_overridden: false,
  created_at: '2026-12-29T21:18:48+08:00',
  user: { id: 1042, email: 'dev-studio@demo.example', username: 'DevStudio' } as any,
  api_key: { id: 301, name: 'codex-0.05' } as any,
  group: { id: 11, name: 'GPT-5.4 独享池' } as any,
  account: { id: 51, name: 'oa-pool-jp-01' },
}

const columns = [
  { key: 'user', label: '用户' },
  { key: 'api_key', label: 'API 密钥' },
  { key: 'account', label: '账号' },
  { key: 'model', label: '模型', sortable: true },
  { key: 'endpoint', label: '端点' },
  { key: 'group', label: '分组' },
  { key: 'stream', label: '类型' },
  { key: 'billing_mode', label: '计费模式' },
  { key: 'tokens', label: 'TOKEN' },
  { key: 'cost', label: '费用' },
  { key: 'latency', label: '延迟' },
  { key: 'created_at', label: '时间', sortable: true },
]

afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  document.body.innerHTML = ''
  setWidth(1440)
})

describe('UsageTable v3 redesign & permission boundaries', () => {
  it('hides cache rate pill on mobile user card while keeping cache amount under token, and shows pill on mobile admin card', () => {
    setWidth(390)
    const userColumns = columns.filter((c) => !['user', 'account'].includes(c.key))

    const userWrapper = mount(UsageTable, {
      attachTo: document.body,
      props: {
        data: [sampleRow],
        columns: userColumns,
        showAccountBilling: false,
        showUpstreamEndpoint: false,
        cacheRateAudience: 'user',
        serverSideSort: true,
        defaultSortKey: 'created_at',
        defaultSortOrder: 'desc',
      },
      global: { plugins: [makeI18n()], stubs: { Icon: true, transition: true } },
    })
    wrappers.push(userWrapper)

    expect(userWrapper.find('[data-test="mobile-sort-controls"]').exists()).toBe(true)
    expect(userWrapper.text()).toContain('77.4K')
    expect(userWrapper.find('[data-testid="latency-cache-rate"]').exists()).toBe(false)
    expect(userWrapper.text()).not.toContain('A $')
    expect(userWrapper.text()).not.toContain('上游:')
    expect(userWrapper.text()).not.toContain('oa-pool-jp-01')

    const adminWrapper = mount(UsageTable, {
      attachTo: document.body,
      props: {
        data: [sampleRow],
        columns,
        showAccountBilling: true,
        showUpstreamEndpoint: true,
        cacheRateAudience: 'admin',
        serverSideSort: true,
      },
      global: { plugins: [makeI18n()], stubs: { Icon: true, transition: true } },
    })
    wrappers.push(adminWrapper)

    expect(adminWrapper.find('[data-testid="latency-cache-rate"]').text()).toContain('99.4%')
    expect(adminWrapper.text()).toContain('A $0.026817')
    expect(adminWrapper.text()).toContain('上游:')
  })

  it('strictly isolates admin fields in detail modal for user /usage and displays them for admin /admin/usage', async () => {
    setWidth(1440)
    const userColumns = columns.filter((c) => !['user', 'account'].includes(c.key))

    const userWrapper = mount(UsageTable, {
      attachTo: document.body,
      props: {
        data: [sampleRow],
        columns: userColumns,
        showAccountBilling: false,
        showUpstreamEndpoint: false,
        cacheRateAudience: 'user',
      },
      global: { plugins: [makeI18n()], stubs: { Icon: true, transition: true } },
    })
    wrappers.push(userWrapper)

    // Desktop user shows cache rate pill under cost
    expect(userWrapper.find('[data-testid="latency-cache-rate"]').text()).toContain('99.4%')

    await userWrapper.get('[data-testid="usage-row-detail-btn"]').trigger('click')
    await flushPromises()
    const userModal = document.body.querySelector('[data-testid="usage-record-detail-modal"]')!
    expect(userModal).not.toBeNull()
    expect(userModal.textContent).toContain('req_demo_9f8a21c40e1b')
    expect(userModal.textContent).toContain('/v1/responses')
    expect(userModal.querySelector('[data-testid="detail-account-billed"]')).toBeNull()
    expect(userModal.querySelector('[data-testid="detail-admin-account"]')).toBeNull()
    expect(userModal.querySelector('[data-testid="detail-admin-upstream-endpoint"]')).toBeNull()
    expect(userModal.querySelector('[data-testid="detail-admin-upstream-model"]')).toBeNull()
    expect(userModal.querySelector('[data-testid="detail-admin-upstream-request-id"]')).toBeNull()
    expect(userModal.textContent).not.toContain('oa-pool-jp-01')
    expect(userModal.textContent).not.toContain('up_resp_7b2d904a1f')
    expect(userModal.textContent).not.toContain('/v1/internal/responses')

    userWrapper.unmount()
    document.body.innerHTML = ''

    const adminWrapper = mount(UsageTable, {
      attachTo: document.body,
      props: {
        data: [sampleRow],
        columns,
        showAccountBilling: true,
        showUpstreamEndpoint: true,
        cacheRateAudience: 'admin',
      },
      global: { plugins: [makeI18n()], stubs: { Icon: true, transition: true } },
    })
    wrappers.push(adminWrapper)

    // First column is NOT sticky so horizontal scroll never clips the left edge of model names
    expect(adminWrapper.find('.sticky-col-left').exists()).toBe(false)

    await adminWrapper.get('[data-testid="usage-row-detail-btn"]').trigger('click')
    await flushPromises()
    const adminModal = document.body.querySelector('[data-testid="usage-record-detail-modal"]')!
    expect(adminModal).not.toBeNull()
    expect(adminModal.querySelector('[data-testid="detail-account-billed"]')?.textContent).toContain('$0.026817')
    expect(adminModal.querySelector('[data-testid="detail-admin-account"]')?.textContent).toContain('oa-pool-jp-01')
    expect(adminModal.querySelector('[data-testid="detail-admin-upstream-endpoint"]')?.textContent).toContain('/v1/internal/responses')
    expect(adminModal.querySelector('[data-testid="detail-admin-upstream-request-id"]')?.textContent).toContain('up_resp_7b2d904a1f')
  })

  it('handles WS mode without queue wait and legacy rows without queue_timing cleanly without fabricating segments', () => {
    setWidth(1440)
    const wsRow: AdminUsageLog = {
      ...sampleRow,
      id: 9014,
      request_type: 'ws_v2',
      openai_ws_mode: true,
      queue_wait_ms: null,
      first_token_ms: null,
      queue_timing: {
        request_body_bytes: 1258291,
        request_body_read_ms: 57,
        status: 'measured',
        source: 'ws',
        scope: 'full',
        queue_clamped: false,
        server_first_token_ms: 4320,
        server_duration_ms: 16640,
        forward_first_token_ms: null,
        forward_duration_ms: 16640,
      },
    }
    const legacyRow: AdminUsageLog = {
      ...sampleRow,
      id: 9013,
      queue_wait_ms: null,
      queue_timing: null,
      first_token_ms: null,
      duration_ms: null,
      output_tokens: 0,
    }

    const wrapper = mount(UsageTable, {
      attachTo: document.body,
      props: { data: [wsRow, legacyRow], columns: [{ key: 'stream', label: '类型' }, { key: 'latency', label: '延迟' }] },
      global: { plugins: [makeI18n()], stubs: { Icon: true, transition: true } },
    })
    wrappers.push(wrapper)

    const rows = wrapper.findAll('tbody tr')
    expect(rows[0].text()).toContain('WS')
    expect(rows[0].get('[data-testid="latency-first-token"]').text()).toBe('4.32s')
    expect(rows[0].get('[data-testid="latency-account-first-token"]').text()).toBe('-')
    // No purple queue segment in WS row with null queue_wait_ms
    expect(rows[0].find('[data-testid="latency-segments"] .bg-violet-500').exists()).toBe(false)
    expect(rows[0].find('[data-testid="latency-segments"] .bg-amber-500').exists()).toBe(true)
    expect(rows[0].find('[data-testid="latency-segments"] .bg-emerald-500').exists()).toBe(true)

    // Legacy row with null duration renders zero filled segments
    expect(rows[1].findAll('[data-testid="latency-segments"] span')).toHaveLength(0)
    expect(rows[1].get('[data-testid="latency-tps"]').text()).toBe('-')
  })
})
