import { expect, it, vi } from 'vitest'
import { cropPortrait, uploadPortrait, uploadPortraitPair } from './portraitCrop'
import { request } from './api'

vi.mock('./api', () => ({ request: vi.fn() }))

it('双图上传只提交版本、两幅裁剪 PNG 和署名，不附带来源下载链接或姓名', async () => {
  const pair = {id:'1'.repeat(64),original:`sync_${'a'.repeat(64)}.png`,card:`sync_${'b'.repeat(64)}.png`}
  vi.mocked(request).mockResolvedValueOnce(pair).mockResolvedValueOnce({...pair,card:'bad.png'})
  const meta = {source:'S',author:'A',license:'CC0',url:'blob:local',name:'甲'}
  const upload = () => uploadPortraitPair(9001,'data:image/png;base64,YQ==','data:image/png;base64,Yg==',meta)
  await expect(upload()).resolves.toEqual(pair)
  expect(request).toHaveBeenCalledWith('/portrait-pairs','POST',{version_id:9001,png:'YQ==',card_png:'Yg==',author:'A',source:'S',license:'CC0'})
  await expect(upload()).rejects.toThrow('头像')
  vi.mocked(request).mockResolvedValueOnce(pair)
  await expect(uploadPortraitPair(9001,pair.original,'data:image/png;base64,Yg==',meta)).resolves.toEqual(pair)
  expect(request).toHaveBeenLastCalledWith('/portrait-pairs','POST',{version_id:9001,original_file:pair.original,png:'',card_png:'Yg==',author:'A',source:'S',license:'CC0'})
})

it('批量上传等比裁切的透明 PNG，只提交纯 base64 和署名', async () => {
  const drawImage = vi.fn()
  const context = vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage } as unknown as CanvasRenderingContext2D)
  vi.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockImplementation(function (this: HTMLCanvasElement, type) {
    expect([this.width, this.height, type]).toEqual([192, 192, 'image/png'])
    return 'data:image/png;base64,YQ=='
  })
  const image = document.createElement('img')
  Object.defineProperties(image, { naturalWidth: { value: 400 }, naturalHeight: { value: 800 } })
  vi.spyOn(window, 'Image').mockImplementation(function () { return image })
  vi.mocked(request).mockResolvedValue({ file: 'saved.png' })
  const meta = { source: 'photo', author: 'author', license: 'CC0' }
  const result = uploadPortrait('https://example.org/a.png', { ...meta, url: 'ignored' } as typeof meta)
  expect(image.crossOrigin).toBe('anonymous')
  expect(image.referrerPolicy).toBe('no-referrer')
  image.dispatchEvent(new Event('load'))
  await expect(result).resolves.toBe('saved.png')
  expect(context).toHaveBeenCalledWith('2d')
  expect(drawImage).toHaveBeenCalledWith(image, 0, 100, 400, 400, 0, 0, 192, 192)
  expect(request).toHaveBeenCalledWith('/portraits', 'POST', { ...meta, png: 'YQ==' })
  cropPortrait(image, 2, 100, 50)
  expect(drawImage).toHaveBeenLastCalledWith(image, 200, 300, 200, 200, 0, 0, 192, 192)
})
