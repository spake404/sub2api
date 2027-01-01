import { defaultPlazaCurrencySettings, formatPlazaPrice, plazaComparableOfficial, type PlazaPriceDisplay } from '@/utils/plazaCurrency'
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import ModelPlazaContent from '../ModelPlazaContent.vue'
import PlazaGroupSection from '../PlazaGroupSection.vue'
import PlazaFilterBar from '../PlazaFilterBar.vue'
import type { ModelPlazaResponse } from '@/api/modelPlaza'
import zh from '@/i18n/locales/zh/dashboard'
import en from '@/i18n/locales/en/dashboard'
import zhOverview from '@/i18n/locales/zh/modelOverview'
import enOverview from '@/i18n/locales/en/modelOverview'

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: false }) }))

const response: ModelPlazaResponse = {
  description: '', usd_to_cny_rate: 7, currency: defaultPlazaCurrencySettings(),
  groups: [{ id: 1, name: 'Demo', description: '', platform: 'deepseek', subscription_type: 'standard', rate_multiplier: 0.5,
    peak_rate_enabled: false, peak_start: '', peak_end: '', peak_rate_multiplier: 1, is_exclusive: false,
    image_rate_independent: false, image_rate_multiplier: 1, video_rate_independent: false, video_rate_multiplier: 1,
    long_context_pricing_enabled: false, models: [] }]
}

async function render(data: ModelPlazaResponse | null = response, locale = 'zh', url = '/model-plaza') {
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: '/model-plaza', component: ModelPlazaContent },
    { path: '/model-overview', component: { template: '<div />' } }
  ] })
  await router.push(url)
  const messages = { zh: { ...zh, modelOverview: zhOverview }, en: { ...en, modelOverview: enOverview } }
  const wrapper = mount(ModelPlazaContent, { props: { response: data, loading: data === null }, global: {
    plugins: [router, createI18n({ legacy: false, locale, messages })],
    stubs: { PlazaGroupSection: true, PlazaFilterBar: true, Icon: true }
  } })
  return { wrapper, router }
}

describe('ModelPlazaContent currency selection', () => {
  it('hides the overview link when guests cannot open it', async () => {
    const { wrapper } = await render()
    expect(wrapper.find('a[href="/model-overview"]').exists()).toBe(true)
    await wrapper.setProps({ showOverview: false })
    expect(wrapper.find('a[href="/model-overview"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each(['zh', 'en'])('applies site settings to all groups and exposes the basis in %s', async locale => {
    const { wrapper } = await render(response, locale)
    expect(wrapper.text()).toContain('1 USD = 7.00 CNY')
    expect(wrapper.findComponent(PlazaGroupSection).props('priceDisplay')).toEqual({ usdToCny: 7, settings: response.currency })
    const settings = { ...defaultPlazaCurrencySettings(), customer_currency: 'CNY' as const, wallet_currency: 'CNY' as const }
    await wrapper.setProps({ response: { ...response, usd_to_cny_rate: 7.2, currency: settings } })
    expect(wrapper.findComponent(PlazaGroupSection).props('priceDisplay')).toEqual({ usdToCny: 7.2, settings })
    expect(wrapper.text()).toContain('CNY')
    wrapper.unmount()
  })

  it('结算汇率独立于广场参考汇率，固定渠道价和已结算报价保持原值', async () => {
    const settlement = { currency: 'CNY' as const, usd_to_cny_rate: 7.3 }
    const { wrapper } = await render({ ...response, usd_to_cny_rate: 8.4, billing_settlement: settlement })
    const display = wrapper.findComponent(PlazaGroupSection).props('priceDisplay') as PlazaPriceDisplay
    expect(display).toEqual({ usdToCny: 7.3, settings: response.currency, settlement })
    expect(plazaComparableOfficial(15, 'USD', display.settlement)).toBeCloseTo(109.5)
    expect(plazaComparableOfficial(15, 'CNY', display.settlement)).toBe(15)
    expect(formatPlazaPrice(109.5e-6, 1e6, 'credit', display)).toBe('¥109.50')
    expect(formatPlazaPrice(2e-6, 1e6, 'credit', display)).toBe('¥2.00')
    wrapper.unmount()
  })

  it('keeps an old backend in explicitly labelled native units', async () => {
    const { wrapper } = await render({ ...response, usd_to_cny_rate: undefined, currency: undefined })
    expect(wrapper.find('[data-currency]').exists()).toBe(false)
    expect(wrapper.text()).toContain('客户价显示站内额度')
    expect(wrapper.findComponent(PlazaGroupSection).props('priceDisplay')).toBeUndefined()
    wrapper.unmount()
  })
  it('applies the linked group and platform after loading and follows query changes', async () => {
    const { wrapper, router } = await render(null, 'zh', '/model-plaza?group_id=1')
    const otherGroup = { ...response.groups[0], id: 2, name: 'Other', platform: 'openai' }
    await wrapper.setProps({ response: { ...response, groups: [...response.groups, otherGroup] }, loading: false })
    const filters = wrapper.findComponent(PlazaFilterBar)
    expect(filters.props()).toMatchObject({ groupId: 1, platform: 'deepseek' })

    await router.push('/model-plaza?group_id=2')
    expect(filters.props()).toMatchObject({ groupId: 2, platform: 'openai' })

    await router.push('/model-plaza')
    expect(filters.props()).toMatchObject({ groupId: 'all', platform: 'all' })
    wrapper.unmount()
  })
})
