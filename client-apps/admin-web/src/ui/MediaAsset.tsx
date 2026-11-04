import type { CSSProperties } from 'react'
import { SvgaPreview } from './SvgaPreview'

export type MediaKind = 'image' | 'svga' | 'video' | 'lottie' | 'audio' | 'empty'

/** Classify a catalog file the same way the app picks a decoder. */
export function mediaKind(url: string, mime = ''): MediaKind {
  if (!url) return 'empty'
  const m = mime.toLowerCase()
  const u = url.toLowerCase()
  if (m.includes('svga') || u.endsWith('.svga')) return 'svga'
  if (m.startsWith('video/') || u.endsWith('.mp4') || u.endsWith('.webm')) return 'video'
  if (m.includes('json') || m.includes('lottie') || u.endsWith('.json')) return 'lottie'
  if (m.startsWith('audio/') || /\.(mp3|aac|m4a|wav|ogg|oga|flac|weba)$/.test(u)) return 'audio'
  return 'image'
}

/**
 * Listing/preview surface: SVG and WebP use a browser &lt;img&gt; (same as
 * today). SVGA plays on a canvas. Video loops muted. Lottie stays a chip —
 * the dashboard has no Lottie runtime.
 */
export function MediaAsset({
  url,
  mime = '',
  className,
  style,
  alt = '',
  maxEdge = 256,
}: {
  url: string
  mime?: string
  className?: string
  style?: CSSProperties
  alt?: string
  maxEdge?: number
}) {
  if (!url) return null
  const kind = mediaKind(url, mime)
  if (kind === 'svga') return <SvgaPreview url={url} className={className} style={style} maxEdge={maxEdge} />
  if (kind === 'video') {
    return <video src={url} className={className} style={style} muted loop playsInline autoPlay />
  }
  if (kind === 'lottie') {
    return (
      <span className="status-pill on" title={url.split('/').pop()} style={style}>
        Lottie
      </span>
    )
  }
  if (kind === 'audio') return null
  return <img src={url} alt={alt} className={className} style={style} loading="lazy" />
}

/** File-picker accept list used wherever SVG already was, plus WebP and SVGA. */
export const IMAGE_PLUS_SVGA_ACCEPT =
  'image/png,image/jpeg,image/webp,image/gif,image/svg+xml,.svga,application/x-svga'
