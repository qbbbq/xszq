// Usage: node tools/compress-web.mjs <directory containing the Godot Web export>
// Keep the originals for HTTP clients that do not advertise Brotli support.
import { readFile, writeFile, rename } from 'node:fs/promises'
import { join } from 'node:path'
import { brotliCompressSync, brotliDecompressSync, constants } from 'node:zlib'

const dir = process.argv[2]
if (!dir || process.argv.length !== 3) throw new Error('请指定 Godot Web 导出目录')
for (const name of ['index.wasm', 'index.pck', 'index.js']) {
  const path = join(dir, name)
  const source = await readFile(path)
  const data = brotliCompressSync(source, { params: { [constants.BROTLI_PARAM_QUALITY]: 6 } })
  if (!brotliDecompressSync(data).equals(source)) throw new Error(`压缩校验失败：${name}`)
  await writeFile(path + '.br.tmp', data, { flag: 'wx' })
  await rename(path + '.br.tmp', path + '.br')
  console.log(`${name}: ${source.length} -> ${data.length} bytes`)
}
