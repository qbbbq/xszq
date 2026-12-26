import { describe, expect, it } from 'vitest'
import type { Slot } from './formations/types'
import type { PlayerRecord } from './types'
import { placePlayer, remap } from './nationPitch'

function player(id: number, positions: string[], player_id = id + 100) {
  return { id, player_id, positions, quality: 2, skill: 'pass', skill_level: 1,
    skill_status: 'implemented' } as PlayerRecord
}

const left: Slot = { slot_id: 1, zone: 'midfield', place: 'left', allowed_positions: ['LM'] }
const right: Slot = { slot_id: 2, zone: 'midfield', place: 'right', allowed_positions: ['RM'] }
const slots = [left, right]
const versatile = player(1, ['LM', 'RM'])
const alternate = player(4, ['LM', 'RM'], versatile.player_id)
const players = new Map([versatile, player(2, ['LM']), player(3, ['LM', 'RM']), alternate]
  .map(p => [p.id, p]))

describe('remap', () => {
  it('moves a versatile player off their original place to keep both players', () => {
    const oldSlots = [left, { ...right, allowed_positions: ['LM', 'RM'] }]
    expect(remap([1, 2], oldSlots, slots, players)).toEqual([2, 1])
  })

  it('prefers the original place over array order when retention ties', () => {
    expect(remap([1, 3], [right, left], slots, players)).toEqual([3, 1])
    expect(remap([0, 3], slots, slots, players)).toEqual([0, 3])
  })

  it('leaves gaps for missing, ineligible or duplicate players', () => {
    expect(remap([2, 99], slots, slots, players)).toEqual([2, 0])
    expect(remap([1, 4], slots, slots, players).filter(Boolean)).toHaveLength(1)
    const invalid = new Map(players).set(1, { ...versatile, skill_status: 'described' })
    expect(remap([1, 0], slots, slots, invalid)).toEqual([0, 0])
  })
})

describe('placePlayer', () => {
  it('moves from index zero and swaps without changing the input', () => {
    const ids = [1, 3]
    expect(placePlayer(ids, slots, players, 0, 1)).toEqual([3, 1])
    expect(ids).toEqual([1, 3])
    expect(placePlayer([1, 0], slots, players, 0, 1)).toEqual([0, 1])
  })

  it('checks both directions and rejects unavailable sources and targets', () => {
    expect(placePlayer([2, 1], slots, players, 0, 1)).toBeNull()
    expect(placePlayer([2, 1], slots, players, 1, 0)).toBeNull()
    expect(placePlayer([1, 99], slots, players, 0, 1)).toBeNull()
    expect(placePlayer([0, 1], slots, players, 0, 1)).toBeNull()
    expect(placePlayer([1, 0], slots, players, 0, 2)).toBeNull()
  })

  it('allows another version only in the same player slot', () => {
    expect(placePlayer([1, 3], slots, players, alternate, 0)).toEqual([4, 3])
    expect(placePlayer([1, 3], slots, players, alternate, 1)).toBeNull()
    expect(placePlayer([1, 0], slots, players, alternate, 1)).toBeNull()
  })

  it('validates pool records even when not cached', () => {
    const candidate = player(5, ['LM'])
    expect(placePlayer([0, 3], slots, players, candidate, 0)).toEqual([5, 3])
    expect(placePlayer([0, 3], slots, players, candidate, 1)).toBeNull()
    expect(placePlayer([0, 3], slots, players, { ...candidate, quality: 7 }, 0)).toBeNull()
  })
})
