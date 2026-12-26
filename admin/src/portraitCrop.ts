import { request } from './api'
import type { PortraitPair } from './types'

type Credits = { source: string; author: string; license: string }

export function loadPortrait(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const image = new Image()
    image.crossOrigin = 'anonymous'
    image.referrerPolicy = 'no-referrer'
    const timer = setTimeout(() => {
      reject(new Error('图片加载超时，请重试或手动上传'))
      image.removeAttribute('src')
    }, 30000)
    image.onload = () => {
      clearTimeout(timer)
      resolve(image)
    }
    image.onerror = () => {
      clearTimeout(timer)
      reject(new Error('无法读取图片，请检查图片格式或改用本地文件'))
    }
    image.src = url
  })
}

export function cropPortrait(image: HTMLImageElement, zoom = 1, x = 50, y = 25): string {
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = 192
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('当前浏览器无法裁剪图片')
  const { naturalWidth: width, naturalHeight: height } = image
  const side = Math.min(width, height) / zoom
  // Position is a percentage of the available travel, biased upward for headshots.
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(image, (width - side) * x / 100, (height - side) * y / 100, side, side, 0, 0, 192, 192)
  const png = canvas.toDataURL('image/png')
  if (!png.startsWith('data:image/png;base64,')) throw new Error('头像导出失败')
  return png
}

export async function uploadCroppedPortrait(dataUrl: string, { source, author, license }: Credits): Promise<string> {
  const png = dataUrl.split(',')[1]
  const result = await request<{ file: string }>('/portraits', 'POST', { png, source, author, license })
  if (!result?.file) throw new Error('服务未返回头像文件名')
  return result.file
}

export async function uploadPortraitPair(versionId: number, photo: string, card: string, { source, author, license }: Credits): Promise<PortraitPair> {
  const synced = /^sync_[0-9a-f]{64}\.png$/
  const result = await request<PortraitPair>('/portrait-pairs', 'POST', {
    version_id: versionId, ...(synced.test(photo) ? {original_file:photo, png:''} : {png:photo.split(',')[1]}),
    card_png: card.split(',')[1], source, author, license,
  })
  if (!result || !/^[0-9a-f]{64}$/.test(result.id) || !synced.test(result.original) || !synced.test(result.card)) {
    throw new Error('服务未返回有效的双版头像')
  }
  return result
}

export async function uploadPortrait(url: string, meta: Credits): Promise<string> {
  return uploadCroppedPortrait(cropPortrait(await loadPortrait(url)), meta)
}
