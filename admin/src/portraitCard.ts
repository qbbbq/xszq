// Local, deterministic rendering at the same resolution as the stored portrait.
// No network requests, user-specific outlines, or native image dependencies.
const side = 192, pixels = side * side
const clamp = (x: number, max = 1) => Math.min(max, Math.max(0, x))
const at = (x: number, y: number) => clamp(y, side - 1) * side + clamp(x, side - 1)

function blur(input: Float32Array, radius: number) {
  const tmp = new Float32Array(pixels), out = new Float32Array(pixels)
  const count = 2 * radius + 1
  for (let y = 0; y < side; y++) {
    let sum = 0
    for (let x = -radius; x <= radius; x++) sum += input[at(x, y)]
    for (let x = 0; x < side; x++) {
      tmp[y * side + x] = sum / count
      sum += input[at(x + radius + 1, y)] - input[at(x - radius, y)]
    }
  }
  for (let x = 0; x < side; x++) {
    let sum = 0
    for (let y = -radius; y <= radius; y++) sum += tmp[at(x, y)]
    for (let y = 0; y < side; y++) {
      out[y * side + x] = sum / count
      sum += tmp[at(x, y + radius + 1)] - tmp[at(x, y - radius)]
    }
  }
  return out
}

// Estimate the subject from the centre of the crop, not a particular skin colour.
// Each scan line votes for a left/right edge. Dynamic programming links them into
// two coherent contours instead of cutting holes at glasses, beard or shirt seams.
function silhouette(rgba: Uint8ClampedArray, light: Float32Array, margin: number) {
  const core = new Float32Array(4096), bg = new Float32Array(4096)
  const bins = new Uint16Array(pixels)
  let mass = 0, moment = 0
  for (let i = 0; i < pixels; i++) {
    const x = i % side, y = Math.floor(i / side), p = 4 * i
    const bucket = (rgba[p] >> 4) * 256 + (rgba[p+1] >> 4) * 16 + (rgba[p+2] >> 4)
    bins[i] = bucket
    if (x < 15 || x > 176 || y < 5) bg[bucket]++
    if (x > 74 && x < 118 && y > 41 && y < 120) core[bucket]++
    if (y > 161 && x > 64 && x < 128) core[bucket]++
  }
  const evidence = new Float32Array(pixels)
  for (let i = 0; i < pixels; i++) {
    const x = i % side, y = Math.floor(i / side), bin = bins[i]
    const odds = Math.log((core[bin] + 1) / (bg[bin] + 1))
    evidence[i] = Math.max(-2.2, Math.min(2.2, odds))
    if (y > 29 && y < 121 && x > 18 && x < 174 && odds > 0) {
      mass += evidence[i]
      moment += x * evidence[i]
    }
  }
  const centre = mass ? Math.round(Math.max(60, Math.min(132, moment/mass))) : 96
  // Fine horizontal lines in scenery (crowds, water, etc.) should not attach
  // to a much smoother cheek. Estimate the penalty relative to this crop.
  const localMean = blur(light, 1)
  const texture = blur(light.map((v,i) => Math.abs(v-localMean[i])), 3)
  const centralTexture = texture.filter((_,i) => Math.abs(i%side-centre)<20 && i>=side*38 && i<side*122).sort()
  const limit = Math.max(4, 2.5 * centralTexture[centralTexture.length >> 1])
  for (let i=0; i<pixels; i++) {
    const y = Math.floor(i/side), x = i%side
    if (y<76) {
      const darkHair = clamp((66-light[i])/30)
      if (light[y*side+centre]<90 && Math.abs(x-centre)<59) {
        evidence[i] += 3.5*darkHair - 3*clamp((light[i]-145)/65)
      }
    }
    if (Math.abs(x-centre)>24 && y<142) {
      evidence[i] -= 5*clamp((texture[i]-limit)/limit)*clamp((light[i]-48)/49)
    }
  }
  const prior = blur(evidence, 2)
  function contour(sign: number) {
    const max = sign > 0 ? side - centre : centre + 1
    const back = new Int16Array(max * side)
    let prev = new Float32Array(max)
    for (let y = 0; y < side; y++) {
      const costs = new Float32Array(max)
      const dome = 43 * Math.sqrt(clamp(1 - ((y-78)/66)**2))
      const neck = y > 112 ? 25 : 0
      const shoulder = clamp((y-141)*2.1, 120)
      const ideal = Math.max(dome, neck, shoulder)
      let fit = 0
      for (let w = 0; w < max; w++) {
        const x = centre + w * sign, i = at(x,y)
        fit += prior[i]
        const edge = Math.abs(light[at(x+2, y)] - light[at(x-2, y)])
        const local = .036 * (w-ideal)**2 - fit - Math.min(edge, 80)*.13
        let best = Infinity, index = w
        for (let k = Math.max(0,w-9); k <= Math.min(max-1,w+9); k++) {
          const cost = prev[k] + .85*(k-w)**2
          if (cost < best) { best = cost; index = k }
        }
        costs[w] = best + local
        back[y*max+w] = index
      }
      prev = costs
    }
    const path = new Float32Array(side)
    let w = prev.indexOf(Math.min(...prev))
    for (let y=side-1; y>=0; y--) {
      path[y] = centre + w * sign
      w = back[y*max+w]
    }
    return path
  }
  const left = contour(-1), right = contour(1)
  const alpha = new Float32Array(pixels)
  for (let y=0; y<side; y++) {
    if (right[y]-left[y]<12) continue
    for (let x=left[y]; x<=right[y]; x++) alpha[y*side+x] = 1
  }
  // Refine only the uncertain strip. A nearby pixel behind a colour boundary
  // is more expensive to reach than one along a cheek or a strand of hair.
  const refined = margin ? traceEdges(alpha, rgba, Math.min(margin, defaultMargin)) : alpha
  return softenMask(expand(refined, Math.max(0,margin-defaultMargin)))
}

function traceEdges(seed:Float32Array, rgba:Uint8ClampedArray, radius:number) {
  const coverage = blur(seed, radius+2)
  const inside = new Float32Array(pixels), outside = new Float32Array(pixels)
  const across = new Float32Array(pixels), down = new Float32Array(pixels)
  function cost(i:number,j:number){
    const r=rgba[i]-rgba[j], g=rgba[i+1]-rgba[j+1], b=rgba[i+2]-rgba[j+2]
    return 1+Math.min(50,(r*r+g*g+b*b)/430)
  }
  for(let i=0;i<pixels;i++){
    inside[i] = coverage[i]>.975 ? 0 : Infinity
    outside[i] = coverage[i]<.025 ? 0 : Infinity
    if(i%side)across[i]=cost(i*4,i*4-4)
    if(i>=side)down[i]=cost(i*4,(i-side)*4)
  }
  function sweep(dist:Float32Array){
    for(let i=0;i<pixels;i++){
      if(i%side)dist[i]=Math.min(dist[i],dist[i-1]+across[i])
      if(i>=side)dist[i]=Math.min(dist[i],dist[i-side]+down[i])
    }
    for(let i=pixels-1;i>=0;i--){
      if((i+1)%side)dist[i]=Math.min(dist[i],dist[i+1]+across[i+1])
      if(i<pixels-side)dist[i]=Math.min(dist[i],dist[i+side]+down[i+side])
    }
  }
  for(let k=0;k<3;k++){sweep(inside);sweep(outside)}
  const result=seed.map((v,i)=>{
    if(!Number.isFinite(inside[i]+outside[i]))return v
    return clamp(.5+(outside[i]-inside[i]+radius*.45)/5)
  })
  return blur(result,1).map(v=>clamp((v-.35)*5))
}

function expand(alpha:Float32Array, margin:number){
  if(!margin)return alpha
  const queue = new Int32Array(pixels)
  let head = 0, tail = 0
  for (let i=0; i<pixels; i++) if (alpha[i]) queue[tail++] = i
  for (let step=0; step<margin; step++) {
    const end = tail
    while (head<end) {
      const i = queue[head++], x = i%side
      for (let dy=-1; dy<=1; dy++) for (let dx=-1; dx<=1; dx++) {
        const j = i+dy*side+dx
        if (x+dx<0 || x+dx>=side || j<0 || j>=pixels || alpha[j]) continue
        alpha[j] = 1
        queue[tail++] = j
      }
    }
  }
  return alpha
}

function softenMask(alpha:Float32Array){
  const soft=blur(blur(alpha,1),1)
  return soft.map((v,i)=>clamp((.84*v+.16*alpha[i]-.31)*2.75))
}

export const defaultMargin = 6
const skinRamp = [[39,23,37],[95,42,42],[155,71,53],[198,101,63],[229,135,83],[247,173,110],[255,203,145],[255,228,179]]
const inkColor = [22, 17, 29]
const navy = [19,20,37]

// Parallel samples favour continuous dark strokes over isolated shadow spots.
function lineStrength(i:number, light:Float32Array, range:number){
  const x=i%side
  if(x<5||x>=side-5||i<5*side||i>=pixels-5*side)return 0
  let best=0
  for(const normal of [1,side,side+1,side-1]){
    const along=normal===1?side:normal===side?1:normal===side+1?side-1:side+1
    const step=normal===1||normal===side?4:3
    const a=i+step*normal,b=i-step*normal
    const center=(2*light[i]+light[i-along]+light[i+along])*.25
    const left=(2*light[a]+light[a-along]+light[a+along])*.25
    const right=(2*light[b]+light[b-along]+light[b+along])*.25
    const ridge=Math.min(left,right)*.7+Math.max(left,right)*.3-center
    const thin=.5*(light[i+normal]+light[i-normal])-light[i]
    best=Math.max(best,ridge+.85*thin)
  }
  return clamp((best/range-.06)*6.2)
}

// Flatten small tonal variations inside a region without averaging across
// glasses, eyebrows or the boundary between the subject and the background.
function simplify(light:Float32Array, alpha:Float32Array, range:number){
  const weights = Float32Array.from({length:256},(_,i)=>Math.exp(-((i/(range*.11))**2)))
  const out = light.slice()
  for(let i=0;i<pixels;i++){
    if(!alpha[i])continue
    const x=i%side,y=Math.floor(i/side)
    let total=0,sum=0
    for(let v=Math.max(0,y-3);v<=Math.min(side-1,y+3);v++){
      for(let u=Math.max(0,x-3);u<=Math.min(side-1,x+3);u++){
        const j=v*side+u
        const weight=alpha[j]*weights[Math.round(Math.abs(light[j]-light[i]))]/(5+(u-x)**2+(v-y)**2)
        total+=weight
        sum+=weight*light[j]
      }
    }
    out[i]=sum/total
  }
  return out
}

/** Process unpremultiplied 192px RGBA without modifying the original crop. */
export function paintCard(photo: Uint8ClampedArray, cutout: boolean, margin = defaultMargin, edits?: Int8Array) {
  if (photo.length !== pixels*4) throw new Error('头像尺寸不正确')
  const lum = new Float32Array(pixels), opacity = new Float32Array(pixels)
  let transparent = 0, visible = 0
  for (let i=0; i<pixels; i++) {
    const p = i*4
    opacity[i] = photo[p+3]/255
    if (opacity[i] < .05) transparent++
    if (opacity[i] > .5) visible++
    lum[i] = .299*photo[p] + .587*photo[p+1] + .114*photo[p+2]
  }
  if (!visible) throw new Error('没有可见的人像')
  const alpha = cutout && transparent < pixels*.005 ? silhouette(photo, lum, clamp(Math.round(margin), 24)) : opacity.slice()
  for (let i=0; i<pixels; i++) alpha[i] = Math.min(alpha[i],opacity[i])
  const tones = lum.filter((_,i) => alpha[i]>.7).sort()
  if (!tones.length) throw new Error('请关闭抠图或重新裁剪')
  const low = tones[Math.floor(tones.length*.035)]
  const range = Math.max(96, tones[Math.floor(tones.length*.985)] - low)
  // Keep the tone mapping fixed while the user touches up the mask.
  if(edits){
    for(let i=0;i<pixels;i++){
      const change=edits[i]/127
      alpha[i]=alpha[i]*(1-Math.abs(change))+opacity[i]*Math.max(0,change)
    }
    if(!alpha.some(v=>v>.5))throw new Error('请保留可见的人像')
  }
  const smooth = simplify(simplify(lum,alpha,range),alpha,range)
  const near = blur(lum, 1), volume = blur(smooth, 5), rim = blur(alpha, 2)
  const warmth = new Float32Array(pixels)
  for (let i=0; i<pixels; i++) {
    const p = i*4
    const r = photo[p], g = photo[p+1], b = photo[p+2]
    warmth[i] = clamp((r-g+2)/16)*clamp((r-b+58)/48)*clamp((smooth[i]-low)/(.28*range))
  }
  const warm = blur(warmth, 2)
  const strokes = lum.map((_,i)=>alpha[i]?lineStrength(i,lum,range):0)
  const softStrokes = blur(strokes,1)
  const out = new Uint8ClampedArray(photo.length)
  for (let i=0; i<pixels; i++) {
    const p = i*4
    if (alpha[i]===0) continue
    const local = (smooth[i]-volume[i])/range
    const base = clamp((smooth[i]-low)/range+.26*local+.35*(lum[i]-smooth[i])/range)**.9
    const value = base*(1-.12*warm[i])+warm[i]*.055
    const tone=value*7, level=Math.floor(tone), t=tone-level
    const mix=.32*t+.68*clamp((t-.36)/.28)
    const face = warm[i]
    const detail=(.4*lum[i]+.6*near[i]-volume[i])/range
    const stroke = (.65*strokes[i]+.35*softStrokes[i])*clamp((smooth[i]-low)/(.22*range))*clamp((.89-value)*4)
    const ink = Math.max(clamp((-detail-.075)*7)*.8,stroke,clamp((.96-rim[i])*3.6))
    for (let c=0; c<3; c++) {
      const lit = navy[c] + 216*(level+mix)/7 + 1.16*(photo[p+c]-lum[i])
      const flesh = skinRamp[level][c]*(1-mix)+skinRamp[Math.min(7,level+1)][c]*mix
      const color = lit * (1-face) + flesh * face
      out[p+c] = color*(1-ink) + inkColor[c]*ink
    }
    out[p+3] = 255*alpha[i]
  }
  return out
}

export function renderCardPortrait(image: HTMLImageElement, zoom: number, x: number, y: number, cutout: boolean, margin = defaultMargin, edits?:Int8Array) {
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = side
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('浏览器不支持本地卡绘')
  const { naturalWidth: w, naturalHeight: h } = image
  const length = Math.min(w,h)/zoom
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(image, (w-length)*x/100, (h-length)*y/100, length, length, 0,0,side,side)
  const frame = ctx.getImageData(0,0,side,side)
  frame.data.set(paintCard(frame.data, cutout, margin, edits))
  ctx.putImageData(frame,0,0)
  return canvas.toDataURL('image/png')
}
