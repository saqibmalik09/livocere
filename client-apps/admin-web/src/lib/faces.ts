/** Face verification review: types + API helpers (perm: faces.review). */

import { apiRoot, get, getAccess, post, put, type ApiResult } from './api'
import { qs, type Page } from './roles'

/** Identity status (mirrors the server's face_identities.status). */
export const FACE_STATUS = { pending: 1, verified: 2, review: 3, duplicate: 4, rejected: 5 } as const

export const faceStatusLabel: Record<number, string> = {
  1: 'Pending',
  2: 'Verified',
  3: 'Needs review',
  4: 'Duplicate',
  5: 'Rejected',
}

export type FaceMatch = { user_id: string; score: number; status: number }

export type FaceIdentity = {
  id: string
  user_id: string
  model_version: string
  image_key: string
  thumb_key: string
  status: number
  quality: number
  matches: FaceMatch[] | null
  device_id: string
  verified_by: string
  created_at: string
  updated_at: string
  username?: string
  full_name?: string
}

export type FaceAttempt = {
  id: string
  user_id: string
  outcome: string
  score: number
  matches: FaceMatch[] | null
  model_version: string
  reason: string
  device_id: string
  created_at: string
  username?: string
}

export type FaceSettings = {
  enabled: boolean
  auto_approve: boolean
  match_threshold: number
  review_threshold: number
  max_accounts_per_face: number
  min_quality: number
  max_attempts_per_hour: number
  max_attempts_per_day: number
  challenge_ttl_secs: number
}

export const facesApi = {
  list: (f: { status?: number; q?: string; before_id?: string; limit?: number }) =>
    get<Page<FaceIdentity>>(`/v1/admin/faces${qs(f)}`),
  detail: (userId: string) =>
    get<{ identity: FaceIdentity; attempts: FaceAttempt[] }>(`/v1/admin/faces/${userId}`),
  attempts: (f: { user_id?: string; before_id?: string; limit?: number }) =>
    get<Page<FaceAttempt>>(`/v1/admin/faces/attempts${qs(f)}`),
  approve: (userId: string, force: boolean): Promise<ApiResult<FaceIdentity>> =>
    post<FaceIdentity>(`/v1/admin/faces/${userId}/approve`, { force }),
  reject: (userId: string): Promise<ApiResult<FaceIdentity>> =>
    post<FaceIdentity>(`/v1/admin/faces/${userId}/reject`, {}),
  // Administrator-only override (perm: faces.verify_manual). Marks a user
  // face-verified with no capture; used when the normal flow is not
  // available to the user. The row carries model_version = 'manual' and
  // NULL embedding server-side, so it never participates in duplicate
  // search.
  verifyManual: (userId: string): Promise<ApiResult<FaceIdentity>> =>
    post<FaceIdentity>(`/v1/admin/faces/${userId}/verify-manual`, {}),
  settings: () => get<FaceSettings>('/v1/admin/faces/settings'),
  saveSettings: (patch: Partial<FaceSettings>) => put<FaceSettings>('/v1/admin/faces/settings', patch),
}

// ─── private image fetch ──────────────────────────────────────────────────────
// Face images live under a private bucket prefix; <img src> cannot carry the
// bearer, so we fetch with it and hand back an object URL. A small bounded
// cache keeps a scroll through the list from re-downloading thumbs.

const thumbCache = new Map<string, string>()
const THUMB_CACHE_MAX = 300

export async function fetchFaceImage(userId: string, kind: 'thumb' | 'full'): Promise<string> {
  const key = `${userId}:${kind}`
  const hit = thumbCache.get(key)
  if (hit) return hit
  const res = await fetch(`${apiRoot()}/v1/admin/faces/${userId}/image?kind=${kind}`, {
    headers: { Authorization: `Bearer ${getAccess()}` },
  })
  if (!res.ok) return ''
  const url = URL.createObjectURL(await res.blob())
  if (thumbCache.size >= THUMB_CACHE_MAX) {
    // Drop the oldest entries (Map iterates in insertion order).
    for (const [k, v] of thumbCache) {
      URL.revokeObjectURL(v)
      thumbCache.delete(k)
      if (thumbCache.size < THUMB_CACHE_MAX) break
    }
  }
  thumbCache.set(key, url)
  return url
}
