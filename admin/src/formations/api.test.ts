import { expect, it, vi } from 'vitest'
import { request } from '../api'
import { formationPlaces } from './api'
import { testPlaces } from './testPlaces'

vi.mock('../api', () => ({ request: vi.fn() }))

it('通过原请求读取固定位置字典', async () => {
  vi.mocked(request).mockResolvedValueOnce({ items: testPlaces })
  expect(await formationPlaces()).toEqual(testPlaces)
  expect(request).toHaveBeenCalledWith('/formations/places')
})
