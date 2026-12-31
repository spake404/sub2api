import type { ModelPlazaGroup, PlazaGroupInsertAfter } from '@/api/modelPlaza'

type Group = Pick<ModelPlazaGroup, 'id' | 'name' | 'rate_multiplier'> & { user_rate_multiplier?: number | null }

export function effectiveRate(group: Group): number {
  return group.user_rate_multiplier ?? group.rate_multiplier
}

export const maxPlazaOrderRules = 50

export function validPlazaOrderRules(rules: readonly PlazaGroupInsertAfter[]): boolean {
  if (!Array.isArray(rules) || rules.length > maxPlazaOrderRules) return false
  const seen = new Set<number>()
  for (const rule of rules) {
    if (!rule || !Number.isSafeInteger(rule.group_id) || !Number.isSafeInteger(rule.after_group_id) ||
        rule.group_id <= 0 || rule.after_group_id <= 0 || rule.group_id === rule.after_group_id || seen.has(rule.group_id)) return false
    seen.add(rule.group_id)
  }
  return true
}

// Sort only the current view, never the API response or the billing inputs.
export function orderPlazaGroups<T extends Group>(groups: readonly T[], rules?: readonly PlazaGroupInsertAfter[]): T[] {
  const ordered = [...groups].sort((a, b) => effectiveRate(a) - effectiveRate(b) || a.name.localeCompare(b.name))
  if (!rules?.length || !validPlazaOrderRules(rules)) return ordered
  for (const { group_id, after_group_id } of rules) {
    const from = ordered.findIndex(group => group.id === group_id)
    const anchor = ordered.findIndex(group => group.id === after_group_id)
    if (from < 0 || anchor < 0) continue
    const [moved] = ordered.splice(from, 1)
    ordered.splice(from < anchor ? anchor : anchor + 1, 0, moved)
  }
  return ordered
}
