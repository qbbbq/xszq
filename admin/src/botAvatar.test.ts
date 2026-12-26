import { createHash } from 'node:crypto'
import { expect, it } from 'vitest'
import { botAvatar } from './botAvatar'

const seeds = [...Array.from({ length: 256 }, (_, i) => i + 1), 2147483647]
const images = seeds.map(seed => decodeURIComponent(botAvatar(seed).split(',')[1]))

it('matches the Godot SVG batch across the persisted seed range', () => {
  expect(createHash('sha256').update(images.join('')).digest('hex')).toBe('d8f893f2c32feca6d93bea0b3c9469d090e4109249c5bbbbf51bc667877519f2')
})

it('produces stable, self-contained SVG image URLs with distinct geometry', () => {
  const parser = new DOMParser()
  for (const [i, svg] of images.entries()) {
    expect(botAvatar(seeds[i])).toBe(`data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`)
    expect(svg).not.toMatch(/[{}]|href|script/)
    expect(parser.parseFromString(svg, 'image/svg+xml').documentElement.localName).toBe('svg')
  }
  expect(new Set(images.map(svg => svg.replace(/#[\da-f]{6}/gi, ''))).size).toBeGreaterThan(250)
})
