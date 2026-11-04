import { useEffect, useRef, type CSSProperties } from 'react'
import { closeMovie, loadSvga, SVGA_STRIDE, type SvgaMovie } from './svga'

/** Plays an SVGA file on a canvas — listing thumbs and the form preview. */
export function SvgaPreview({
  url,
  className,
  style,
  maxEdge = 256,
}: {
  url: string
  className?: string
  style?: CSSProperties
  maxEdge?: number
}) {
  const canvasRef = useRef<HTMLCanvasElement>(null)

  useEffect(() => {
    if (!url) return
    const canvas = canvasRef.current
    if (!canvas) return
    let stop = false
    let raf = 0
    let movie: SvgaMovie | null = null
    let visible = true
    const io = new IntersectionObserver(
      (entries) => {
        visible = entries.some((e) => e.isIntersecting)
      },
      { threshold: 0.01 },
    )
    io.observe(canvas)

    const tick = (now: number) => {
      if (stop) return
      raf = requestAnimationFrame(tick)
      if (!visible || !movie) return
      const ctx = canvas.getContext('2d')
      if (!ctx) return
      drawSvga(ctx, canvas, movie, now)
    }

    void loadSvga(url, maxEdge).then((m) => {
      if (stop) {
        if (m) closeMovie(m)
        return
      }
      movie = m
      if (m) raf = requestAnimationFrame(tick)
    })

    return () => {
      stop = true
      cancelAnimationFrame(raf)
      io.disconnect()
      if (movie) closeMovie(movie)
      movie = null
    }
  }, [url, maxEdge])

  return <canvas ref={canvasRef} className={className} style={style} aria-hidden />
}

function drawSvga(ctx: CanvasRenderingContext2D, canvas: HTMLCanvasElement, m: SvgaMovie, now: number) {
  const w = canvas.clientWidth || 48
  const h = canvas.clientHeight || 48
  const dpr = Math.min(2, window.devicePixelRatio || 1)
  const bw = Math.max(1, Math.round(w * dpr))
  const bh = Math.max(1, Math.round(h * dpr))
  if (canvas.width !== bw || canvas.height !== bh) {
    canvas.width = bw
    canvas.height = bh
  }
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, w, h)
  if (m.width <= 0 || m.height <= 0 || m.frames <= 0) return
  const dur = (m.frames * 1000) / Math.max(1, m.fps)
  const frame = Math.floor((now % dur) * m.fps / 1000) % m.frames
  const scale = Math.min(w / m.width, h / m.height)
  const ox = (w - m.width * scale) / 2
  const oy = (h - m.height * scale) / 2
  for (const s of m.sprites) {
    const i = frame * SVGA_STRIDE
    const alpha = s.data[i]!
    if (alpha <= 0.001) continue
    const bmp = m.bitmaps.get(s.imageKey)
    if (!bmp) continue
    const a = s.data[i + 1]!
    const b = s.data[i + 2]!
    const c = s.data[i + 3]!
    const d = s.data[i + 4]!
    const tx = s.data[i + 5]!
    const ty = s.data[i + 6]!
    const lw = s.data[i + 7]!
    const lh = s.data[i + 8]!
    const sx = lw > 0 ? lw / bmp.width : 1
    const sy = lh > 0 ? lh / bmp.height : 1
    ctx.save()
    ctx.globalAlpha = Math.max(0, Math.min(1, alpha))
    ctx.setTransform(a * sx * scale * dpr, b * sx * scale * dpr, c * sy * scale * dpr, d * sy * scale * dpr, (tx * scale + ox) * dpr, (ty * scale + oy) * dpr)
    ctx.drawImage(bmp, 0, 0)
    ctx.restore()
  }
}
