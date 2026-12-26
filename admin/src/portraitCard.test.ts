import { describe, expect, it } from 'vitest'
import { paintCard } from './portraitCard'
import { brushStroke } from './portraitBrush'

const size = 192
function fixture() {
  const rgba = new Uint8ClampedArray(size * size * 4)
  for (let y = 0; y < size; y++) for (let x = 0; x < size; x++) {
    const face = ((x - 90) / 47) ** 2 + ((y - 76) / 63) ** 2 < 1
    const shirt = y > 132 && Math.abs(x - 96) < y - 100
    rgba.set(face ? [176, 112, 78, 255] : shirt ? [20, 42, 80, 255] : [60, 189, 202, 255], (y * size + x) * 4)
  }
  return rgba
}

describe('本地球星卡绘', () => {
  it('快划连续擦除，补回只修改经过的位置，撤销可复用原笔迹',()=>{
    const photo=fixture()
    const erased=brushStroke(undefined,[{x:58,y:65},{x:122,y:65}],3,false)
    const restored=brushStroke(erased,[{x:90,y:65}],2,true)
    const result=paintCard(photo,true,6,restored)
    const alpha=(x:number,y:number)=>result[(y*size+x)*4+3]
    expect(erased[65*size+90]).toBe(-127)
    expect(alpha(90,65)).toBe(255)
    expect(alpha(75,65)).toBe(0)
    expect(alpha(90,76)).toBe(255)
    expect(result.some((v,i)=>i%4===3 && v>0 && v<255)).toBe(true)
  })
  it('补回不凭空填充透明原图，擦掉整张头像时拒绝导出',()=>{
    const photo=fixture()
    photo[3]=0
    const restored=brushStroke(undefined,[{x:0,y:0}],6,true)
    expect(paintCard(photo,true,6,restored)[3]).toBe(0)
    expect(()=>paintCard(photo,true,6,new Int8Array(size*size).fill(-127))).toThrow('保留可见')
  })
  it('补回发顶、双耳和肩线，不把纯色背景一起补回', () => {
    const photo = fixture()
    for (let y=0;y<size;y++) for (let x=0;x<size;x++) {
      if (x>=86 && x<=94 && y>=8 && y<=16 || y>=74 && y<=80 && (x>=38 && x<=44 || x>=136 && x<=142)) {
        photo.set([116,85,65,255],(y*size+x)*4)
      }
    }
    const auto = paintCard(photo,true), tight = paintCard(photo,true,0), wide = paintCard(photo,true,15)
    const index = (x:number,y:number)=>(y*size+x)*4+3
    for (const [x,y] of [[90,10],[40,77],[140,77],[41,157],[151,157]]) expect(auto[index(x,y)],`${x},${y}`).toBeGreaterThan(200)
    expect(auto[index(30,77)]).toBe(0)
    expect(auto[index(40,77)]).toBeGreaterThan(tight[index(40,77)])
    expect(wide[index(34,77)]).toBe(255)
    expect(wide[index(0,0)]).toBe(0)
  })
  it('去除背景、保留面部和球衣，原始数据不变', () => {
    const photo = fixture(), before = photo.slice()
    const result = paintCard(photo, true)
    const alpha = (x: number, y: number) => result[(y*size+x)*4+3]
    expect(alpha(5, 6)).toBe(0)
    expect(alpha(24, 90)).toBe(0)
    expect(alpha(90, 83)).toBe(255)
    expect(alpha(108, 182)).toBe(255)
    expect(result[(83*size+90)*4]).not.toBe(176)
    expect(photo.every((v, i) => v === before[i])).toBe(true)
  })
  it('关闭抠图或已有透明通道时原样保留透明度', () => {
    const photo = fixture()
    expect(paintCard(photo, false)[3]).toBe(255)
    for (let i=3;i<8000;i+=4) photo[i] = i%128
    const result = paintCard(photo, true)
    expect(result.every((v,i) => i%4!==3 || v === photo[i])).toBe(true)
  })
  it('不接收空图或不完整的像素缓冲区', () => {
    expect(() => paintCard(new Uint8ClampedArray(128), true)).toThrow()
    expect(() => paintCard(new Uint8ClampedArray(size*size*4), true)).toThrow()
  })
})
