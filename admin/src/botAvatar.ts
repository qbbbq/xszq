import source from '../../client/assets/portraits/bot_avatar.gd?raw'

// Read only the JSON atlas, never execute the client script.
const data = source.match(/const ATLAS = (\{[\s\S]*?\})\r?\n\r?\n/)
if (!data) throw new Error('Missing bot avatar atlas')
const { svg, layers } = JSON.parse(data[1]) as { svg: string; layers: Record<string, string[]> }

export function botAvatar(seed: number): string {
  let state = seed >>> 0
  let result = svg
  for (const [key, options] of Object.entries(layers)) {
    state = (Math.imul(1664525, state) + 1013904223) >>> 0
    state ^= state >>> 16
    result = result.replaceAll(`{${key}}`, options[(state >>> 8) % options.length])
  }
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(result)}`
}
