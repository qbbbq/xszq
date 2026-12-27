import { shallowRef } from 'vue'
export interface Identity { username: string; root: boolean; permissions: string[]; draw?: string }
export const identity = shallowRef<Identity | null>(null)
export function can(permission: string): boolean {
  const current = identity.value
  if (!current) return true // standalone components; the shell requires an authenticated session
  if (permission.startsWith('draw.') && current.draw && current.draw !== 'write' && !(current.draw === 'read' && permission === 'draw.view')) return false
  return current.root || current.permissions.includes(permission)
}