import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import RechargeCreditEstimator from '../RechargeCreditEstimator.vue'

const getModelPlaza = vi.hoisted(() => vi.fn())
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string, values?: Record<string, string>) => [key, ...Object.values(values ?? {})].join(' ') }) }))

const unavailable = 'editorial.payment.estimatorUnavailable'
const officialPricing = { input_price: 1e-6, output_price: 2e-6 }

describe('recharge credit estimator pricing', () => {
  beforeEach(() => { getModelPlaza.mockReset() })

  it.each(['unavailable', 'empty', 'reference-only'])('does not estimate when pricing is %s', async (scenario) => {
    if (scenario === 'unavailable') getModelPlaza.mockRejectedValue(new Error('disabled'))
    if (scenario === 'empty') getModelPlaza.mockResolvedValue({ groups: [] })
    if (scenario === 'reference-only') {
      getModelPlaza.mockResolvedValue({ groups: [{ rate_multiplier: 0.5, models: [{ name: 'reference-model', pricing: null, official_pricing: officialPricing }] }] })
    }
    const wrapper = mount(RechargeCreditEstimator, { props: { creditedAmount: 10 } })
    await flushPromises()
    expect(wrapper.text()).toContain(unavailable)
    expect(wrapper.find('button').exists()).toBe(false)
    wrapper.unmount()
  })

  it('uses the site token prices and the effective user rate', async () => {
    getModelPlaza.mockResolvedValue({ groups: [{
      id: 1, name: 'Test group', rate_multiplier: 1, user_rate_multiplier: 0.5,
      models: [{ name: 'site-model', pricing: { billing_mode: 'token', input_price: 0.001, output_price: 0.004 }, official_pricing: officialPricing }]
    }] })
    const wrapper = mount(RechargeCreditEstimator, { props: { creditedAmount: 20 } })
    await flushPromises()
    expect(wrapper.text()).not.toContain(unavailable)
    expect(wrapper.get('button').text()).toContain('siteRate 0.5')
    expect(wrapper.get('button').text()).not.toContain('officialPriceShare')
    expect(wrapper.text()).toContain('20K')
    expect(wrapper.text()).toContain('5K')
    wrapper.unmount()
  })

  it.each([{ ids: [2] }, { ids: [] }])('honors configured group IDs $ids', async ({ ids }) => {
    const pricing = { billing_mode: 'token', input_price: 1e-6, output_price: 2e-6 }
    getModelPlaza.mockResolvedValue({
      recharge_estimator_group_ids: ids,
      groups: [
        { id: 1, name: 'First', rate_multiplier: 1, models: [{ name: 'first-model', pricing }] },
        { id: 2, name: 'Second', rate_multiplier: 1, models: [{ name: 'second-model', pricing }] }
      ]
    })
    const wrapper = mount(RechargeCreditEstimator, { props: { creditedAmount: 10 } })
    await flushPromises()
    if (ids.length) {
      await wrapper.get('button').trigger('click')
      expect(wrapper.findAll('[role="option"]').map(option => option.text())).toEqual([
        expect.stringContaining('second-model')
      ])
    } else {
      expect(wrapper.text()).toContain(unavailable)
    }
    wrapper.unmount()
  })

  it('compares the yuan cost of the recharge with the official USD price', async () => {
    getModelPlaza.mockResolvedValue({ usd_to_cny_rate: 7, groups: [{
      id: 1, name: 'Test group', rate_multiplier: 0.08,
      models: [{ name: 'site-model', pricing: { billing_mode: 'token', ...officialPricing }, official_pricing: officialPricing }]
    }] })
    const wrapper = mount(RechargeCreditEstimator, { props: {
      creditedAmount: 100, paymentQuote: { currency: 'CNY', min: 100, max: 105 }
    } })
    await flushPromises()
    expect(wrapper.get('button').text()).toContain('officialPriceShare 1.14%–1.2%')
    await wrapper.get('button').trigger('click')
    expect(wrapper.get('[role="option"]').text()).toContain('officialPriceShare 1.14%–1.2%')
    await wrapper.setProps({
      creditedAmount: 0,
      paymentQuote: undefined,
      baseRecharge: { currency: 'CNY', creditsPerPaymentUnit: 2 }
    })
    expect(wrapper.get('button').text()).toContain('baseOfficialPriceShare 0.57%')
    expect(wrapper.get('[role="option"]').text()).toContain('baseOfficialPriceShare 0.57%')
    wrapper.unmount()
  })
})
