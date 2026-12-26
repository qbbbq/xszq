import { onUnmounted, ref } from 'vue'
import { findPortrait, type PortraitSource } from './portraitSources'
import { cropPortrait, loadPortrait } from './portraitCrop'

export interface Subject {id?:number;name:string;country:string;original_name?:string;portrait_file?:string;portrait_default?:boolean}
export interface Match {source?:PortraitSource; preview?:string; status:string}
export const missing = (row:Subject) => row.portrait_default || !row.portrait_file || row.portrait_file==='face_default.png'
export const identity = (row:Subject) => JSON.stringify([row.country,row.name,row.original_name])

// Keep each candidate's displayed crop identical to the bytes approved for upload.
export function usePortraitReview(){
  const results=ref<Record<string,Match>>({})
  let generation=0
  onUnmounted(()=>{generation++})
  async function search(rows:Subject[]){
    const current=++generation
    const queue=[...new Map(rows.filter(missing).map(row=>[identity(row),row])).values()]
    const previous=results.value
    results.value={}
    for(const row of queue){
      const k=identity(row)
      results.value[k]=previous[k]?.preview ? previous[k] : {status:'匹配中'}
    }
    async function worker(){
      while(current===generation && queue.length){
        const row=queue.shift()!, key=identity(row), match=results.value[key]
        if(match.preview) continue
        try {
          const source=await findPortrait(row.name,row.country,row.original_name)
          if(current!==generation)return
          if(!source){match.status='待补充';continue}
          match.source=source
          match.preview=cropPortrait(await loadPortrait(source.url),...source.crop ?? [])
          match.status='待审核'
        } catch {match.status='加载失败'}
      }
    }
    await Promise.all([worker(),worker(),worker()])
  }
  return {results,search}
}
