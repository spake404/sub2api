import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import RechargeCreditEstimator from '../RechargeCreditEstimator.vue'

const getModelPlaza = vi.hoisted(() => vi.fn())
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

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
    expect(wrapper.get('button').text()).toContain('-50%')
    expect(wrapper.text()).toContain('20K')
    expect(wrapper.text()).toContain('5K')
    wrapper.unmount()
  })
})
