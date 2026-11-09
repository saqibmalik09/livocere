/**
 * SVGA 1.x (zip + movie.spec) and 2.0 (zlib protobuf) decoder for dashboard
 * listing/preview. Same wire format the Android SvgaLoader plays in-app.
 */

export const SVGA_STRIDE = 9

export type SvgaSprite = { imageKey: string; data: Float32Array }

export type SvgaMovie = {
  width: number
  height: number
  fps: number
  frames: number
  sprites: SvgaSprite[]
  bitmaps: Map<string, ImageBitmap>
}

const MAX_UNCOMPRESSED = 40 << 20

export async function loadSvga(url: string, maxEdge = 256): Promise<SvgaMovie | null> {
  try {
    const res = await fetch(url)
    if (!res.ok) return null
    const raw = new Uint8Array(await res.arrayBuffer())
    if (raw.byteLength < 4) return null
    const body = raw[0] === 0x50 && raw[1] === 0x4b ? await decodeV1(raw) : await decodeV2(raw)
    if (!body) return null
    return buildMovie(body, maxEdge)
  } catch {
    return null
  }
}

type RawSprite = { imageKey: string; frames: Float32Array[] }
type RawMovie = {
  width: number
  height: number
  fps: number
  frames: number
  images: Map<string, Uint8Array>
  sprites: RawSprite[]
}

async function decodeV1(raw: Uint8Array): Promise<RawMovie | null> {
  const files = await unzip(raw)
  if (!files) return null
  const specBytes = files.get('movie.spec')
  if (!specBytes) return null
  let root: Record<string, unknown>
  try {
    root = JSON.parse(new TextDecoder().decode(specBytes)) as Record<string, unknown>
  } catch {
    return null
  }
  const movie = (root.movie || {}) as Record<string, unknown>
  const vb = (movie.viewBox || {}) as Record<string, unknown>
  const width = num(vb.width)
  const height = num(vb.height)
  let fps = Math.floor(num(movie.fps)) || 20
  const frames = Math.floor(num(movie.frames))
  if (frames <= 0 || width <= 0 || height <= 0) return null
  if (fps <= 0) fps = 20

  const images = new Map<string, Uint8Array>()
  const imgJson = root.images as Record<string, string> | undefined
  if (imgJson) {
    for (const [k, v] of Object.entries(imgJson)) {
      const bytes =
        files.get(v) || files.get(`${v}.png`) || files.get(k) || files.get(`${k}.png`) || inlinePng(v)
      if (bytes) images.set(k, bytes)
    }
  } else {
    for (const [n, b] of files) {
      if (n === 'movie.spec') continue
      images.set(n.replace(/\.png$/i, ''), b)
    }
  }

  const sprites: RawSprite[] = []
  const sArr = (root.sprites || []) as Record<string, unknown>[]
  for (const sp of sArr) {
    const list: Float32Array[] = []
    const fArr = (sp.frames || []) as Record<string, unknown>[]
    for (const fr of fArr) {
      const out = new Float32Array(SVGA_STRIDE)
      out[1] = 1
      out[4] = 1
      out[0] = num(fr.alpha)
      const layout = (fr.layout || {}) as Record<string, unknown>
      out[7] = num(layout.width)
      out[8] = num(layout.height)
      const tr = fr.transform as Record<string, unknown> | undefined
      if (tr) {
        out[1] = num(tr.a, 1)
        out[2] = num(tr.b)
        out[3] = num(tr.c)
        out[4] = num(tr.d, 1)
        out[5] = num(tr.tx)
        out[6] = num(tr.ty)
      }
      list.push(out)
    }
    sprites.push({ imageKey: String(sp.imageKey || ''), frames: list })
  }
  return { width, height, fps, frames, images, sprites }
}

async function decodeV2(raw: Uint8Array): Promise<RawMovie | null> {
  const body = await inflateZlib(raw)
  if (!body) return null
  const r = new Reader(body, 0, body.length)
  let width = 0
  let height = 0
  let fps = 20
  let frames = 0
  const images = new Map<string, Uint8Array>()
  const sprites: RawSprite[] = []
  while (r.hasMore()) {
    const key = r.varint()
    const field = key >>> 3
    const wire = key & 7
    if (field === 2) {
      const p = r.sub()
      while (p.hasMore()) {
        const k = p.varint()
        switch (k >>> 3) {
          case 1:
            width = p.float()
            break
          case 2:
            height = p.float()
            break
          case 3:
            fps = p.varint()
            break
          case 4:
            frames = p.varint()
            break
          default:
            p.skip(k & 7)
        }
      }
    } else if (field === 3) {
      const e = r.sub()
      let k = ''
      let v: Uint8Array | null = null
      while (e.hasMore()) {
        const ek = e.varint()
        if (ek >>> 3 === 1) k = e.string()
        else if (ek >>> 3 === 2) v = e.bytes()
        else e.skip(ek & 7)
      }
      if (v) images.set(k, v)
    } else if (field === 4) {
      sprites.push(parseSprite(r.sub()))
    } else {
      r.skip(wire)
    }
  }
  if (frames <= 0 || width <= 0 || height <= 0) return null
  if (fps <= 0) fps = 20
  return { width, height, fps, frames, images, sprites }
}

function parseSprite(s: Reader): RawSprite {
  let imageKey = ''
  const frames: Float32Array[] = []
  while (s.hasMore()) {
    const k = s.varint()
    if (k >>> 3 === 1) imageKey = s.string()
    else if (k >>> 3 === 2) frames.push(parseFrame(s.sub()))
    else s.skip(k & 7)
  }
  return { imageKey, frames }
}

function parseFrame(f: Reader): Float32Array {
  const out = new Float32Array(SVGA_STRIDE)
  out[1] = 1
  out[4] = 1
  let hasTransform = false
  while (f.hasMore()) {
    const k = f.varint()
    switch (k >>> 3) {
      case 1:
        out[0] = f.float()
        break
      case 2: {
        const l = f.sub()
        while (l.hasMore()) {
          const lk = l.varint()
          if (lk >>> 3 === 3) out[7] = l.float()
          else if (lk >>> 3 === 4) out[8] = l.float()
          else l.skip(lk & 7)
        }
        break
      }
      case 3: {
        hasTransform = true
        out[1] = 0
        out[4] = 0
        const tr = f.sub()
        while (tr.hasMore()) {
          const tk = tr.varint()
          const n = tk >>> 3
          if (n >= 1 && n <= 6) out[n] = tr.float()
          else tr.skip(tk & 7)
        }
        break
      }
      default:
        f.skip(k & 7)
    }
  }
  if (!hasTransform) {
    out[1] = 1
    out[4] = 1
  }
  return out
}

async function buildMovie(raw: RawMovie, maxEdge: number): Promise<SvgaMovie | null> {
  const bitmaps = new Map<string, ImageBitmap>()
  const target = Math.max(32, maxEdge * 2)
  for (const [k, bytes] of raw.images) {
    if (!isPng(bytes) && !isJpeg(bytes)) continue
    const blob = new Blob([bytes as BlobPart], { type: isPng(bytes) ? 'image/png' : 'image/jpeg' })
    try {
      const bmp = await createImageBitmap(blob)
      if (Math.max(bmp.width, bmp.height) > target) {
        const scale = target / Math.max(bmp.width, bmp.height)
        const resized = await createImageBitmap(bmp, {
          resizeWidth: Math.max(1, Math.round(bmp.width * scale)),
          resizeHeight: Math.max(1, Math.round(bmp.height * scale)),
        })
        bmp.close()
        bitmaps.set(k, resized)
      } else {
        bitmaps.set(k, bmp)
      }
    } catch {
      /* skip a sprite the browser cannot decode */
    }
  }
  const sprites: SvgaSprite[] = []
  for (const rs of raw.sprites) {
    const imageKey = resolveKey(rs.imageKey, bitmaps)
    if (!imageKey) continue
    const data = new Float32Array(raw.frames * SVGA_STRIDE)
    const n = Math.min(raw.frames, rs.frames.length)
    for (let i = 0; i < n; i++) data.set(rs.frames[i]!, i * SVGA_STRIDE)
    sprites.push({ imageKey, data })
  }
  if (sprites.length === 0) {
    for (const b of bitmaps.values()) b.close()
    return null
  }
  return {
    width: raw.width,
    height: raw.height,
    fps: raw.fps,
    frames: raw.frames,
    sprites,
    bitmaps,
  }
}

export function closeMovie(m: SvgaMovie) {
  for (const b of m.bitmaps.values()) b.close()
  m.bitmaps.clear()
}

/** One replaceable sprite in a file, as the dashboard offers it for mapping. */
export type SvgaSpriteKey = {
  /** Image key — exactly the string the app matches a slot against. */
  key: string
  /** Layout box in view-box units on the sprite's first visible frame. */
  x: number
  y: number
  width: number
  height: number
  /** Object URL of the placeholder art; free it with [releaseSvgaKeys]. */
  src: string
}

/**
 * The sprite keys inside an SVGA, in draw order, with each placeholder's
 * picture so an admin can see which slot is which. No sprite is rasterised —
 * this is the raw decode plus a blob per image, so listing a 400 KB file costs
 * nothing like playing it.
 */
export async function loadSvgaKeys(url: string): Promise<SvgaSpriteKey[]> {
  try {
    const res = await fetch(url)
    if (!res.ok) return []
    const raw = new Uint8Array(await res.arrayBuffer())
    if (raw.byteLength < 4) return []
    const body = raw[0] === 0x50 && raw[1] === 0x4b ? await decodeV1(raw) : await decodeV2(raw)
    if (!body) return []
    const out: SvgaSpriteKey[] = []
    const seen = new Set<string>()
    for (const s of body.sprites) {
      if (!s.imageKey || seen.has(s.imageKey)) continue
      const bare = s.imageKey.replace(/\.png$/i, '')
      const bytes = body.images.get(s.imageKey) || body.images.get(bare) || body.images.get(`${bare}.png`)
      if (!bytes) continue
      seen.add(s.imageKey)
      const f = s.frames.find((fr) => (fr[0] ?? 0) > 0.001) || s.frames[0]
      out.push({
        key: s.imageKey,
        x: Math.round(f?.[5] ?? 0),
        y: Math.round(f?.[6] ?? 0),
        width: Math.round((f?.[7] ?? 0) * Math.abs(f?.[1] ?? 1)),
        height: Math.round((f?.[8] ?? 0) * Math.abs(f?.[4] ?? 1)),
        src: URL.createObjectURL(new Blob([bytes as BlobPart], { type: isJpeg(bytes) ? 'image/jpeg' : 'image/png' })),
      })
    }
    return out
  } catch {
    return []
  }
}

export function releaseSvgaKeys(keys: SvgaSpriteKey[]) {
  for (const k of keys) URL.revokeObjectURL(k.src)
}

function resolveKey(key: string, bitmaps: Map<string, ImageBitmap>): string | null {
  if (!key) return null
  if (bitmaps.has(key)) return key
  const bare = key.replace(/\.png$/i, '')
  if (bitmaps.has(bare)) return bare
  if (bitmaps.has(`${bare}.png`)) return `${bare}.png`
  return null
}

function isPng(b: Uint8Array): boolean {
  return b.length > 8 && b[0] === 0x89 && b[1] === 0x50 && b[2] === 0x4e && b[3] === 0x47
}

function isJpeg(b: Uint8Array): boolean {
  return b.length > 3 && b[0] === 0xff && b[1] === 0xd8 && b[2] === 0xff
}

function inlinePng(v: string): Uint8Array | null {
  if (v.length < 64) return null
  try {
    const bin = atob(v)
    const out = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
    return isPng(out) ? out : null
  } catch {
    return null
  }
}

function num(v: unknown, fallback = 0): number {
  const n = typeof v === 'number' ? v : Number(v)
  return Number.isFinite(n) ? n : fallback
}

class Reader {
  buf: Uint8Array
  pos: number
  end: number
  constructor(buf: Uint8Array, pos: number, end: number) {
    this.buf = buf
    this.pos = pos
    this.end = end
  }
  hasMore() {
    return this.pos < this.end
  }
  varint(): number {
    let shift = 0
    let result = 0
    while (shift < 35) {
      const b = this.buf[this.pos++]!
      result |= (b & 0x7f) << shift
      if ((b & 0x80) === 0) return result >>> 0
      shift += 7
    }
    throw new Error('varint')
  }
  float(): number {
    const view = new DataView(this.buf.buffer, this.buf.byteOffset + this.pos, 4)
    this.pos += 4
    return view.getFloat32(0, true)
  }
  sub(): Reader {
    const len = this.varint()
    const r = new Reader(this.buf, this.pos, this.pos + len)
    this.pos += len
    return r
  }
  bytes(): Uint8Array {
    const len = this.varint()
    const out = this.buf.subarray(this.pos, this.pos + len)
    this.pos += len
    return out
  }
  string(): string {
    return new TextDecoder().decode(this.bytes())
  }
  skip(wire: number) {
    if (wire === 0) this.varint()
    else if (wire === 1) this.pos += 8
    else if (wire === 2) {
      const n = this.varint()
      this.pos += n
    } else if (wire === 5) this.pos += 4
    else throw new Error('wire')
  }
}

function u16(b: Uint8Array, o: number) {
  return b[o]! | (b[o + 1]! << 8)
}
function u32(b: Uint8Array, o: number) {
  return (u16(b, o) + u16(b, o + 2) * 65536) >>> 0
}

async function unzip(raw: Uint8Array): Promise<Map<string, Uint8Array> | null> {
  const out = new Map<string, Uint8Array>()
  let o = 0
  let total = 0
  while (o + 30 <= raw.length && raw[o] === 0x50 && raw[o + 1] === 0x4b && raw[o + 2] === 3 && raw[o + 3] === 4) {
    const method = u16(raw, o + 8)
    const comp = u32(raw, o + 18)
    const nameLen = u16(raw, o + 26)
    const extra = u16(raw, o + 28)
    const name = new TextDecoder().decode(raw.subarray(o + 30, o + 30 + nameLen))
    const start = o + 30 + nameLen + extra
    const packed = raw.subarray(start, start + comp)
    o = start + comp
    const base = name.split('/').pop() || name
    if (!base || base.startsWith('.')) continue
    let data: Uint8Array
    if (method === 0) data = packed
    else if (method === 8) {
      const inflated = await inflateRaw(packed)
      if (!inflated) return null
      data = inflated
    } else {
      continue
    }
    total += data.byteLength
    if (total > MAX_UNCOMPRESSED) return null
    out.set(base, data)
  }
  return out.size ? out : null
}

async function inflateRaw(data: Uint8Array): Promise<Uint8Array | null> {
  try {
    const ds = new DecompressionStream('deflate-raw')
    const stream = new Blob([data as BlobPart]).stream().pipeThrough(ds)
    return new Uint8Array(await new Response(stream).arrayBuffer())
  } catch {
    return null
  }
}

async function inflateZlib(data: Uint8Array): Promise<Uint8Array | null> {
  try {
    const ds = new DecompressionStream('deflate')
    const stream = new Blob([data as BlobPart]).stream().pipeThrough(ds)
    const out = new Uint8Array(await new Response(stream).arrayBuffer())
    if (out.byteLength > MAX_UNCOMPRESSED) return null
    return out
  } catch {
    if (data.length > 2) return inflateRaw(data.subarray(2))
    return null
  }
}
