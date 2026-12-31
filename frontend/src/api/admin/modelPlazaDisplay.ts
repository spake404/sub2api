import { apiClient } from '../client'
import type { PlazaGroupInsertAfter } from '../modelPlaza'

interface DisplayConfig {
  insert_after: PlazaGroupInsertAfter[]
}

const path = '/admin/model-plaza/display'

export async function getModelPlazaDisplay(): Promise<DisplayConfig> {
  return (await apiClient.get<DisplayConfig>(path)).data
}

export async function updateModelPlazaDisplay(config: DisplayConfig): Promise<DisplayConfig> {
  return (await apiClient.put<DisplayConfig>(path, config)).data
}
