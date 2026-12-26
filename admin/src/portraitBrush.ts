export type Point = {x:number; y:number}

// Signed opacity: -127 erases, 0 uses the inferred mask, 127 restores the
// source pixel. Measure distance to the segment so fast strokes never skip.
export function brushStroke(previous:Int8Array|undefined, points:Point[], radius:number, restore:boolean) {
  const size=192
  const mask=previous?.slice() ?? new Int8Array(size*size)
  const coverage=new Float32Array(mask.length)
  for(let n=0;n<points.length;n++){
    const a=points[Math.max(0,n-1)], b=points[n]
    const dx=b.x-a.x, dy=b.y-a.y, length=dx*dx+dy*dy
    const left=Math.max(0,Math.floor(Math.min(a.x,b.x)-radius-1))
    const top=Math.max(0,Math.floor(Math.min(a.y,b.y)-radius-1))
    const right=Math.min(size,Math.ceil(Math.max(a.x,b.x)+radius+1))
    const bottom=Math.min(size,Math.ceil(Math.max(a.y,b.y)+radius+1))
    for(let y=top;y<bottom;y++)for(let x=left;x<right;x++){
      const u=x+.5-a.x, v=y+.5-a.y
      const t=length?Math.min(1,Math.max(0,(u*dx+v*dy)/length)):0
      const weight=radius+.5-Math.hypot(u-t*dx,v-t*dy)
      const i=y*size+x
      coverage[i]=Math.max(coverage[i],Math.min(1,weight))
    }
  }
  const target=restore?127:-127
  for(let i=0;i<mask.length;i++)mask[i]=Math.round(mask[i]+(target-mask[i])*coverage[i])
  return mask
}
