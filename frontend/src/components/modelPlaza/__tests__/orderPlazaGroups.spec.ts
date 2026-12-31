import { describe, expect, it } from 'vitest'
import { maxPlazaOrderRules, orderPlazaGroups } from '../orderPlazaGroups'

const groups = [
  { id: 1, name: 'B', rate_multiplier: 1, sort_order: -10 },
  { id: 2, name: 'A', rate_multiplier: 1, user_rate_multiplier: null, sort_order: 2 },
  { id: 3, name: 'C', rate_multiplier: 4, user_rate_multiplier: 0, sort_order: 5 },
  { id: 4, name: 'A', rate_multiplier: 2, user_rate_multiplier: 1, sort_order: 0 }
]
const move = (group_id: number, after_group_id: number) => ({ group_id, after_group_id })

describe('orderPlazaGroups', () => {
  it('keeps the stable effective rate and localized name order for missing, empty or malformed rules', () => {
    const tooMany = Array.from({ length: maxPlazaOrderRules + 1 }, (_, i) => move(i + 1, i + 2))
    for (const rules of [undefined, [], tooMany, [move(1, 3), move(4, 4)], [move(1, 3), move(1, 2)], [move(1, 3), move(-1, 2)]]) {
      expect(orderPlazaGroups(groups, rules).map(g => g.id)).toEqual([3, 2, 4, 1])
    }
  })

  it('moves only visible pairs in sequence, in either direction, without touching inputs', () => {
    const ordered = orderPlazaGroups(groups, [move(1, 3), move(2, 99), move(99, 4), move(3, 2)])
    expect(ordered.map(g => g.id)).toEqual([1, 2, 3, 4])
    expect(ordered[2]).toBe(groups[2])
    expect(groups.map(g => g.id)).toEqual([1, 2, 3, 4])
    expect(orderPlazaGroups(groups, [move(3, 1)]).map(g => g.id)).toEqual([2, 4, 1, 3])
  })
})
