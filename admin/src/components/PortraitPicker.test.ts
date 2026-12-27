import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import { beforeEach, expect, it, vi } from 'vitest'
import PortraitPicker from './PortraitPicker.vue'
import { findPortrait, type PortraitSource } from '../portraitSources'
import { cropPortrait, loadPortrait, uploadCroppedPortrait, uploadPortraitPair } from '../portraitCrop'

vi.mock('../portraitSources', () => ({ findPortrait: vi.fn() }))
vi.mock('../portraitCrop', () => ({ loadPortrait: vi.fn(), cropPortrait: vi.fn(), uploadCroppedPortrait: vi.fn(), uploadPortraitPair: vi.fn() }))
const render = vi.hoisted(() => vi.fn())
vi.mock('../portraitCard', () => ({ defaultMargin: 6, renderCardPortrait: render }))

const source = { name: '球员甲', source: 'https://example.org/photo', url: 'image', author: '摄影者', license: 'CC0' }
const props = { name: '甲', country: '日本', originalName: 'A' }
const open = (initial?: PortraitSource | null) => mount(PortraitPicker, {
  props: { ...props, initial }, global: { plugins: [ElementPlus], stubs: { teleport: true } },
})
beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(loadPortrait).mockResolvedValue(new Image())
  vi.mocked(cropPortrait).mockReturnValue('data:image/png;base64,YQ==')
})

it('仅显式查询，按 QID 和姓名重试，忽略晚到的图片和查询', async () => {
  let finish!: (value: PortraitSource) => void
  let loaded!: (image: HTMLImageElement) => void
  vi.mocked(findPortrait).mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    .mockResolvedValueOnce(source).mockResolvedValueOnce(null)
  vi.mocked(loadPortrait).mockReturnValueOnce(new Promise(resolve => { loaded = resolve }))
  const w = open()
  await flushPromises()
  expect(findPortrait).not.toHaveBeenCalled()
  await w.get('.search button').trigger('click')
  expect(findPortrait).toHaveBeenCalledWith('甲', '日本', 'A', undefined)
  const query = w.get('.search input')
  await query.setValue('q123')
  await w.get('.search button').trigger('click')
  expect(findPortrait).toHaveBeenLastCalledWith('甲', '日本', 'A', 'Q123')
  await query.setValue('新姓名')
  await w.get('.search button').trigger('click')
  expect(findPortrait).toHaveBeenLastCalledWith('新姓名', '日本')
  finish(source)
  loaded(new Image())
  await flushPromises()
  expect(w.text()).toContain('未找到')
  expect(w.find('img').exists()).toBe(false)
  expect(loadPortrait).toHaveBeenCalledTimes(1)
})

const pair = {id:'1'.repeat(64),original:`sync_${'a'.repeat(64)}.png`,card:`sync_${'b'.repeat(64)}.png`}
it('取消不上传，绑定锁定且失败后可切换候选重试，不重复上传',async()=>{
  const confirmReplace=vi.fn().mockReturnValueOnce(false).mockReturnValue(true)
  let reject!: (error:Error)=>void
  const bind=vi.fn().mockReturnValueOnce(new Promise((_,fail)=>{reject=fail})).mockResolvedValue(undefined)
  const w=mount(PortraitPicker,{props:{...props,initial:source,versionId:9001,confirmReplace,bind},global:{plugins:[ElementPlus],stubs:{teleport:true}}})
  await flushPromises()
  render.mockReturnValueOnce('data:image/png;base64,Yg==')
  vi.mocked(uploadPortraitPair).mockResolvedValueOnce(pair)
  await w.get('[data-test=render-card]').trigger('click')
  await w.get('.el-checkbox input').setValue(true)
  const save=w.get('button.el-button--primary')
  await save.trigger('click');await flushPromises()
  expect(uploadPortraitPair).not.toHaveBeenCalled()
  await save.trigger('click');await flushPromises()
  expect(bind).toHaveBeenCalledWith(pair.card,pair)
  expect(w.get('[data-test=original-choice]').attributes('disabled')).toBeDefined()
  expect(w.get('input[type=file]').attributes('disabled')).toBeDefined()
  reject(Error('绑定失败'));await flushPromises()
  expect(w.text()).toContain('绑定失败')
  expect(w.emitted('saved')).toBeUndefined()
  await w.get('[data-test=original-choice]').trigger('click')
  expect(w.get('[data-test=original-choice]').attributes('aria-pressed')).toBe('true')
  expect(w.get('button.el-button--primary').attributes('disabled')).toBeUndefined()
  await w.get('button.el-button--primary').trigger('click');await flushPromises()
  expect(bind).toHaveBeenCalledTimes(2)
  expect(bind).toHaveBeenLastCalledWith(pair.original,pair)
  expect(uploadPortraitPair).toHaveBeenCalledTimes(1)
  expect(w.emitted('saved')).toEqual([[pair.original,pair]])
})

it('卡绘失败仍能重新确认并只上传原片',async()=>{
  const w=mount(PortraitPicker,{props:{...props,versionId:9001,initial:source},global:{plugins:[ElementPlus],stubs:{teleport:true}}})
  await flushPromises()
  render.mockImplementationOnce(()=>{throw Error()})
  await w.get('[data-test=render-card]').trigger('click')
  vi.mocked(uploadCroppedPortrait).mockResolvedValueOnce(pair.original)
  await w.get('.el-checkbox input').setValue(true)
  await w.get('button.el-button--primary').trigger('click');await flushPromises()
  expect(uploadPortraitPair).not.toHaveBeenCalled()
  expect(w.emitted('saved')).toEqual([[pair.original]])
})

it.each([{file:pair.original},{file:pair.card,pair}])('单图或双图重制均沿用本站原片和许可，不重新裁剪或外查',async(saved)=>{
  const fetch=vi.spyOn(window,'fetch').mockResolvedValueOnce(Response.json(source))
  const w=mount(PortraitPicker,{props:{...props,versionId:9001,...saved},global:{plugins:[ElementPlus],stubs:{teleport:true}}})
  await flushPromises()
  if (!saved.pair) {
    expect(w.get('img[alt="当前已同步头像"]').attributes('src')).toBe('/admin/media/portraits/' + pair.original)
    expect(w.get('button.el-button--primary').attributes('disabled')).toBeDefined()
  }
  await w.get('[data-test=reuse]').trigger('click');await flushPromises()
  expect(fetch).toHaveBeenCalledWith(`/admin/media/portrait-credits/${pair.original}`)
  expect(loadPortrait).toHaveBeenCalledWith(`/admin/media/portraits/${pair.original}`)
  expect(cropPortrait).not.toHaveBeenCalled()
  expect(findPortrait).not.toHaveBeenCalled()
  render.mockReturnValueOnce('data:image/png;base64,Yg==')
  vi.mocked(uploadPortraitPair).mockResolvedValueOnce(pair)
  await w.get('[data-test=render-card]').trigger('click')
  await w.get('.el-checkbox input').setValue(true)
  await w.get('button.el-button--primary').trigger('click');await flushPromises()
  expect(uploadPortraitPair).toHaveBeenCalledWith(9001,pair.original,'data:image/png;base64,Yg==',expect.objectContaining({author:source.author,license:source.license,source:source.source}))
  expect(w.emitted('saved')).toEqual([[pair.card,pair]])
})
it('导入精修稿不重新套滤镜，保留原片并要求重新确认',async()=>{
  const w=mount(PortraitPicker,{props:{...props,versionId:9001,initial:source},global:{plugins:[ElementPlus],stubs:{teleport:true}}})
  const originalURL=window.URL
  window.URL=class extends URL {
    static createObjectURL=()=> 'blob:art'
    static revokeObjectURL=vi.fn()
  }
  try{
    await flushPromises()
    await w.get('.el-checkbox input').setValue(true)
    const file=w.get('[data-test=artwork]')
    Object.defineProperty(file.element,'files',{value:[new File([],'art.png',{type:'image/png'})]})
    vi.mocked(cropPortrait).mockReturnValueOnce('data:image/png;base64,Yg==')
    await file.trigger('change');await flushPromises()
    expect(render).not.toHaveBeenCalled()
    expect(w.get('[data-test=card-preview] img').attributes('src')).toContain('Yg==')
    expect(w.get('button.el-button--primary').attributes('disabled')).toBeDefined()
    vi.mocked(uploadPortraitPair).mockResolvedValueOnce(pair)
    await w.get('.el-checkbox input').setValue(true)
    await w.get('button.el-button--primary').trigger('click');await flushPromises()
    expect(uploadPortraitPair).toHaveBeenCalledWith(9001,'data:image/png;base64,YQ==','data:image/png;base64,Yg==',expect.objectContaining({author:source.author}))
  }finally{window.URL=originalURL;w.unmount()}
})
it('本地制作卡绘，改变裁剪或抠除选项时废弃旧候选和确认，上传两图并回传所选版本', async () => {
  const w = mount(PortraitPicker, {props:{...props,versionId:9001},global:{plugins:[ElementPlus],stubs:{teleport:true}}})
  const originalURL = window.URL
  window.URL = class extends URL {
    static createObjectURL = () => 'blob:local'
    static revokeObjectURL = vi.fn()
  }
  try {
    await flushPromises()
    const input = w.get('input[type=file]')
    Object.defineProperty(input.element, 'files', {value:[new File([], 'photo.png', {type:'image/png'})]})
    await input.trigger('change'); await flushPromises()
    expect(findPortrait).not.toHaveBeenCalled()
    expect(loadPortrait).toHaveBeenCalledWith('blob:local')
    expect(w.text()).toContain('两版均会上传')
    expect(w.text()).toContain('发布')
    const cutout = w.get<HTMLInputElement>('[data-test=cutout]')
    expect(cutout.element.checked).toBe(true)
    const make = w.get('[data-test=render-card]')
    const save = w.get('button.el-button--primary')
    render.mockReturnValueOnce('data:image/png;base64,Yg==').mockReturnValue('data:image/png;base64,Yw==')
    await make.trigger('click')
    expect(render).toHaveBeenCalledWith(expect.any(Image), 1, 50, 25, true, 6)
    expect(w.get('[data-test=card-preview] img').attributes('src')).toContain('Yg==')
    await w.get('input[aria-label="作者"]').setValue('摄影师')
    await w.get('input[aria-label="许可"]').setValue('已取得授权')
    await w.get('.el-checkbox input').setValue(true)
    expect(save.attributes('disabled')).toBeUndefined()
    await w.get('input[aria-label="边缘保留"]').setValue('12')
    expect(render).toHaveBeenLastCalledWith(expect.any(Image), 1, 50, 25, true, 12)
    expect(w.get('[data-test=card-preview] img').attributes('src')).toContain('Yw==')
    expect(save.attributes('disabled')).toBeDefined()
    await w.get('input[type=range]').setValue('2')
    expect(w.find('[data-test=card-choice] img').exists()).toBe(false)
    expect(save.attributes('disabled')).toBeDefined()
    await make.trigger('click')
    await cutout.setValue(false)
    expect(w.find('[data-test=card-choice] img').exists()).toBe(false)
    await make.trigger('click')
    expect(render).toHaveBeenLastCalledWith(expect.any(Image), 2, 50, 25, false, 12)
    await w.get('[data-test=original-choice]').trigger('click')
    expect(w.get('[data-test=card-preview] img').attributes('src')).toContain('YQ==')
    expect(uploadPortraitPair).not.toHaveBeenCalled()
    vi.mocked(uploadPortraitPair).mockResolvedValueOnce(pair)
    await w.get('.el-checkbox input').setValue(true)
    await save.trigger('click'); await flushPromises()
    expect(uploadPortraitPair).toHaveBeenCalledWith(9001,'data:image/png;base64,YQ==','data:image/png;base64,Yw==',
      {source:'手动上传',author:'摄影师',license:'已取得授权'})
    expect(w.emitted('saved')).toEqual([[pair.original,pair]])
  } finally { window.URL = originalURL }
})

it('已保存配对只切换，不重复生成、外查或上传，切人清除配对', async () => {
  const w = mount(PortraitPicker, {props:{...props,versionId:9001,pair,file:pair.original},global:{plugins:[ElementPlus],stubs:{teleport:true}}})
  await flushPromises()
  expect(w.get('[data-test=card-preview] img').attributes('src')).toBe(`/admin/media/portraits/${pair.original}`)
  expect(w.find('[data-test=cutout]').exists()).toBe(false)
  await w.get('[data-test=card-choice]').trigger('click')
  await w.get('button.el-button--primary').trigger('click')
  expect(w.emitted('saved')).toEqual([[pair.card,pair]])
  await w.setProps({versionId:9002,pair:undefined,file:'face_default.png'})
  expect(w.find('[data-test=card-choice]').exists()).toBe(false)
  for (const fn of [findPortrait, loadPortrait, render, uploadCroppedPortrait, uploadPortraitPair]) expect(fn).not.toHaveBeenCalled()
})

it('生成失败清除原候选，切换版本后不回传上一个版本的上传结果', async () => {
  const w = mount(PortraitPicker, {props:{...props,initial:source,versionId:9001},global:{plugins:[ElementPlus],stubs:{teleport:true}}})
  await flushPromises()
  const make = w.get('[data-test=render-card]')
  const save = w.get('button.el-button--primary')
  render.mockReturnValueOnce('data:image/png;base64,Yg==').mockImplementationOnce(() => { throw Error() }).mockReturnValueOnce('data:image/png;base64,Yw==')
  await make.trigger('click')
  await w.get('.el-checkbox input').setValue(true)
  await make.trigger('click')
  expect(w.get('[role=alert]').text()).toContain('生成失败')
  expect(save.attributes('disabled')).toBeDefined()
  expect(w.find('[data-test=card-choice] img').exists()).toBe(false)
  let finish!: (value:typeof pair) => void
  vi.mocked(uploadPortraitPair).mockReturnValueOnce(new Promise(resolve => {finish=resolve}))
  await make.trigger('click')
  await w.get('.el-checkbox input').setValue(true)
  await save.trigger('click')
  await w.setProps({versionId:9002,initial:undefined})
  finish(pair); await flushPromises()
  expect(w.emitted('saved')).toBeUndefined()
  expect(w.find('[data-test=card-preview]').exists()).toBe(false)
})

it('复用候选图，审核后才上传，失败可重试且只回传文件名', async () => {
  const w = open(source)
  await flushPromises()
  expect(findPortrait).not.toHaveBeenCalled()
  expect(w.text()).toContain('摄影者')
  const save = w.get('button.el-button--primary')
  expect(save.attributes('disabled')).toBeDefined()
  await w.get('input[type=range]').setValue('2')
  expect(cropPortrait).toHaveBeenLastCalledWith(expect.any(Image), 2, 50, 25)
  await w.get('input[type=checkbox]').setValue(true)
  vi.mocked(uploadCroppedPortrait).mockRejectedValueOnce(new Error('上传失败')).mockResolvedValueOnce('saved.png')
  await save.trigger('click')
  await flushPromises()
  expect(w.text()).toContain('上传失败')
  expect(w.emitted('saved')).toBeUndefined()
  expect(w.get('button.el-button--primary').attributes('disabled')).toBeUndefined()
  await w.get('button.el-button--primary').trigger('click')
  await flushPromises()
  expect(uploadCroppedPortrait).toHaveBeenCalledTimes(2)
  expect(uploadCroppedPortrait).toHaveBeenCalledWith(w.get('img').attributes('src'), source)
  expect(w.emitted('saved')).toEqual([['saved.png']])
})

it('已查无结果时不重复搜索，拒绝其他格式并释放手动上传的图片地址', async () => {
  const w = open(null)
  await flushPromises()
  expect(findPortrait).not.toHaveBeenCalled()
  const input = w.get('input[type=file]')
  const files = [new File([], 'a.gif', { type: 'image/gif' })]
  Object.defineProperty(input.element, 'files', { value: files })
  await input.trigger('change')
  expect(w.get('[role=alert]').text()).toContain('PNG')
  const revoke = vi.fn()
  const originalURL = window.URL
  window.URL = class extends URL {
    static createObjectURL = () => 'blob:local'
    static revokeObjectURL = revoke
  }
  try {
    files[0] = new File([], 'a.jpg', { type: 'image/jpeg' })
    await input.trigger('change')
    await flushPromises()
    expect(revoke).toHaveBeenCalledWith('blob:local')
    expect(w.find('img').exists()).toBe(true)
    expect(w.get('button.el-button--primary').attributes('disabled')).toBeDefined()
    await w.get('input[aria-label="作者"]').setValue('摄影师')
    await w.get('input[aria-label="许可"]').setValue('已取得授权')
    await w.get('input[type=checkbox]').setValue(true)
    expect(w.get('button.el-button--primary').attributes('disabled')).toBeUndefined()
    await w.get('input[aria-label="作者"]').setValue('另一位摄影师')
    expect(w.get('button.el-button--primary').attributes('disabled')).toBeDefined()
  } finally { window.URL = originalURL }
})
