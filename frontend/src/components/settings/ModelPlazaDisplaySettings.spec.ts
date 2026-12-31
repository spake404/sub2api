import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import en from '@/i18n/locales/en/admin/settings'
import common from '@/i18n/locales/en/common'
import ModelPlazaDisplaySettings from './ModelPlazaDisplaySettings.vue'

vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn(), put: vi.fn() } }))
enableAutoUnmount(afterEach)
afterEach(() => vi.resetAllMocks())

const path = '/admin/model-plaza/display'
const groups = [{ id: 1, name: 'Alpha' }, { id: 2, name: 'Beta' }]
async function render() {
  const wrapper = mount(ModelPlazaDisplaySettings, {
    props: { groups },
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { ...common, admin: en } } })] }
  })
  await flushPromises()
  return wrapper
}

describe('ModelPlazaDisplaySettings', () => {
  it('loads stale IDs, adds a valid pair and saves separately, including an explicit reset', async () => {
    vi.mocked(apiClient.get).mockResolvedValue({ data: { insert_after: [{ group_id: 99, after_group_id: 1 }] } })
    vi.mocked(apiClient.put).mockResolvedValue({ data: { insert_after: [] } })
    const wrapper = await render()
    expect(apiClient.get).toHaveBeenCalledWith(path)
    expect(wrapper.get('select').text()).toContain('#99')
    expect(wrapper.get('select').text()).toContain('Alpha')
    const button = (text: string) => wrapper.findAll('button').find(b => b.text() === text)!
    await button('Remove rule').trigger('click')
    await button('Add rule').trigger('click')
    const [move, anchor] = wrapper.findAll('select')
    await move.setValue(1)
    await anchor.setValue(1)
    expect(wrapper.get('.btn-primary').attributes('disabled')).toBeDefined()
    await anchor.setValue(2)
    await wrapper.get('.btn-primary').trigger('click')
    await flushPromises()
    expect(apiClient.put).toHaveBeenCalledWith(path, { insert_after: [{ group_id: 1, after_group_id: 2 }] })
    expect(wrapper.get('[role=status]').text()).toBe('Group order saved')
    await button('Add rule').trigger('click')
    await wrapper.findAll('select')[2].setValue(1)
    await wrapper.findAll('select')[3].setValue(2)
    expect(wrapper.get('.btn-primary').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[role=status]').exists()).toBe(false)
    await button('Remove rule').trigger('click')
    await button('Remove rule').trigger('click')
    await wrapper.get('.btn-primary').trigger('click')
    expect(apiClient.put).toHaveBeenLastCalledWith(path, { insert_after: [] })
  })

  it('prevents a failed read from clearing rules and keeps drafts on save failure', async () => {
    vi.mocked(apiClient.get).mockRejectedValueOnce(new Error()).mockResolvedValue({ data: { insert_after: [{ group_id: 2, after_group_id: 1 }] } })
    vi.mocked(apiClient.put).mockRejectedValueOnce(new Error())
    const wrapper = await render()
    expect(wrapper.find('.btn-primary').exists()).toBe(false)
    await wrapper.get('button').trigger('click')
    await flushPromises()
    await wrapper.get('.btn-primary').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role=alert]').text()).toContain('Could not save')
    expect(wrapper.get('select').element.value).toBe('2')
  })
})
