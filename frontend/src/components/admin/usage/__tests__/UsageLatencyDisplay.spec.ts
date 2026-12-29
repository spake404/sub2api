import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import UsageTable from '../UsageTable.vue'
import enDashboard from '@/i18n/locales/en/dashboard'
import zhDashboard from '@/i18n/locales/zh/dashboard'
import adminPage from '@/views/admin/UsageView.vue?raw'
import userPage from '@/views/user/UsageView.vue?raw'
import { serverLatency } from './fixtures/serverLatency'

vi.mock('@/stores/app', () => ({ useAppStore: () => ({}) }))

const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); document.body.innerHTML = '' })

const locales = {
  en: { usage: enDashboard.usage, empty: { noData: 'No data' }, common: { noData: 'No data' } },
  zh: { usage: zhDashboard.usage, empty: { noData: '暂无数据' }, common: { noData: '暂无数据' } },
}
function global(locale: 'en' | 'zh') {
  return { plugins: [createI18n({ legacy: false, locale, messages: locales })] }
}

describe('two-column server latency display', () => {
  it('is shared by both admin and user usage pages', () => {
    for (const page of [adminPage, userPage]) {
      expect(page).toContain("import UsageTable from '@/components/admin/usage/UsageTable.vue'")
      expect(page).toContain('<UsageTable')
      expect(page).not.toContain('enable-timing-details')
    }
  })

  for (const locale of ['en', 'zh'] as const) {
    for (const audience of ['admin', 'user'] as const) {
      it(`renders measured body, upload, queue, request/account TTFT, duration and TPS in ${locale} ${audience}`, () => {
        const wrapper = mount(UsageTable, {
          props: {
            data: [{ ...serverLatency, queue_timing: { ...serverLatency.queue_timing!, request_body_bytes: 2048, request_body_read_ms: 12 } }],
            columns: [{ key: 'latency', label: 'Latency' }],
            cacheRateAudience: audience,
            showAccountBilling: audience === 'admin',
          },
          global: global(locale),
        })
        wrappers.push(wrapper)
        const latency = wrapper.get('[data-testid="latency-bar"]').element.parentElement!
        expect(latency.textContent).toContain('2 KB')
        expect(latency.textContent).toContain('12ms')
        expect(latency.textContent).toContain('97ms')
        expect(latency.textContent).toContain('2.02s')
        expect(latency.textContent).toContain('1.92s')
        expect(latency.textContent).toContain('18.95s')
        expect(wrapper.get('[data-testid="latency-first-token"]').text()).toBe('2.02s')
        expect(wrapper.get('[data-testid="latency-account-first-token"]').text()).toBe('1.92s')
        expect(wrapper.get('[data-testid="latency-duration"]').text()).toBe('18.95s')
        expect(wrapper.get('[data-testid="latency-tps"]').text()).toBe('10.6 tok/s')
        expect(wrapper.get('[data-testid="latency-segments"]').exists()).toBe(true)
        const titles = Array.from(latency.querySelectorAll('[title]')).map(node => node.getAttribute('title')).join(' ')
        expect(titles).toContain(locale === 'zh' ? '服务端' : 'Server')
        expect(wrapper.get('th').text()).toBe('Latency')
      })
    }

    it(`keeps missing and historical values honest without fabrication in ${locale}`, async () => {
      const wrapper = mount(UsageTable, {
        props: {
          columns: [{ key: 'latency', label: 'Latency' }],
          data: [{
            ...serverLatency,
            queue_wait_ms: null,
            queue_timing: { ...serverLatency.queue_timing!, status: 'unknown' },
            first_token_ms: null,
            duration_ms: null,
            output_tokens: 0,
          }],
        },
        global: global(locale),
      })
      wrappers.push(wrapper)
      expect(wrapper.get('[data-testid="latency-first-token"]').text()).toBe('-')
      expect(wrapper.get('[data-testid="latency-account-first-token"]').text()).toBe('-')
      expect(wrapper.get('[data-testid="latency-duration"]').text()).toBe('-')
      expect(wrapper.get('[data-testid="latency-tps"]').text()).toBe('-')

      await wrapper.setProps({ data: [{ ...serverLatency, queue_timing: null, queue_wait_ms: null }] })
      expect(wrapper.get('[data-testid="latency-first-token"]').text()).toBe('1.92s')
      expect(wrapper.get('[data-testid="latency-account-first-token"]').text()).toBe('-')
      expect(wrapper.get('[data-testid="latency-duration"]').text()).toBe('18.85s')

      const empty = mount(UsageTable, { props: { data: [], columns: [{ key: 'latency', label: 'Latency' }] }, global: global(locale) })
      wrappers.push(empty)
      expect(empty.text()).toContain(locales[locale].empty.noData)
    })
  }
})
