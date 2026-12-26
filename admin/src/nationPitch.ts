import { integer } from './exchange'
import type { Slot } from './formations/types'
import { playerError } from './nations'
import type { PlayerRecord } from './types'

export function remap(ids: number[], oldSlots: Slot[], newSlots: Slot[], players: Map<number, PlayerRecord>): number[] {
  const candidates = newSlots.map(slot => ids.flatMap((id, i) => {
    const p = players.get(id)
    if (!integer(id) || !p || !integer(p.player_id) || playerError(p, slot)) return []
    return [{ id, identity: p.player_id, same: oldSlots[i]?.place === slot.place }]
  }))
  const used = new Set<number>()
  const lineup = newSlots.map(() => 0)
  let best = lineup.slice()
  let retained = 0
  let unchanged = 0

  function search(i: number, same: number) {
    if (used.size + newSlots.length - i < retained) return
    if (i === newSlots.length) {
      if (used.size > retained || (used.size === retained && same > unchanged)) {
        best = lineup.slice()
        retained = used.size
        unchanged = same
      }
      return
    }
    for (const candidate of candidates[i]) {
      if (used.has(candidate.identity)) continue
      used.add(candidate.identity)
      lineup[i] = candidate.id
      search(i + 1, same + Number(candidate.same))
      used.delete(candidate.identity)
    }
    lineup[i] = 0
    search(i + 1, same)
  }
  search(0, 0)
  return best
}

export function placePlayer(ids: number[], slots: Slot[], players: Map<number, PlayerRecord>, from: number | PlayerRecord, to: number): number[] | null {
  if (!slots[to] || ids.length !== slots.length) return null
  const p = typeof from === 'number' ? players.get(ids[from]) : from
  if (!p || !integer(p.id) || !integer(p.player_id) || playerError(p, slots[to])) return null

  const next = ids.slice()
  if (typeof from === 'number') {
    if (!slots[from] || !ids[from] || from === to) return null
    if (ids[to]) {
      const other = players.get(ids[to])
      if (!other || playerError(other, slots[from])) return null
    }
    next[from] = ids[to]
  }
  next[to] = p.id
  const seen = new Set<number>()
  for (const [i, id] of next.entries()) {
    if (id === 0) continue
    const identity = i === to ? p.player_id : players.get(id)?.player_id
    if (!identity || !integer(identity) || seen.has(identity)) return null
    seen.add(identity)
  }
  return next
}
