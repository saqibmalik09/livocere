import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import {
  FACE_STATUS,
  faceStatusLabel,
  facesApi,
  fetchFaceImage,
  type FaceAttempt,
  type FaceIdentity,
  type FaceMatch,
} from '../lib/faces'
import { when } from '../lib/roles'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { Drawer } from '../ui/Org'

/** Status filter tabs: review first — that is the work queue. */
const TABS: { value: number; label: string }[] = [
  { value: FACE_STATUS.review, label: 'Needs review' },
  { value: FACE_STATUS.duplicate, label: 'Duplicates' },
  { value: FACE_STATUS.pending, label: 'Pending' },
  { value: FACE_STATUS.verified, label: 'Verified' },
  { value: FACE_STATUS.rejected, label: 'Rejected' },
  { value: 0, label: 'All' },
]

function parseMatches(raw: FaceIdentity['matches']): FaceMatch[] {
  if (!raw) return []
  if (Array.isArray(raw)) return raw
  return []
}

function bestScore(matches: FaceMatch[]): number | null {
  if (!matches.length) return null
  return Math.max(...matches.map((m) => m.score))
}

function FacePill({ status }: { status: number }) {
  const cls =
    status === FACE_STATUS.verified
      ? 'on'
      : status === FACE_STATUS.rejected || status === FACE_STATUS.duplicate
        ? 'off'
        : 'warn'
  return <span className={`status-pill ${cls}`}>{faceStatusLabel[status] || status}</span>
}

/** Authenticated thumbnail: fetch with the bearer, render the object URL. */
function FaceThumb({ userId, size = 56 }: { userId: string; size?: number }) {
  const [src, setSrc] = useState('')
  useEffect(() => {
    let alive = true
    void fetchFaceImage(userId, 'thumb').then((u) => {
      if (alive) setSrc(u)
    })
    return () => {
      alive = false
    }
  }, [userId])
  return src ? (
    <img
      src={src}
      alt=""
      width={size}
      height={size}
      className="face-thumb"
      style={{ width: size, height: size }}
    />
  ) : (
    <div className="face-thumb face-thumb--empty" style={{ width: size, height: size }} />
  )
}

export function FacesPage() {
  const [status, setStatus] = useState<number>(FACE_STATUS.review)
  const [q, setQ] = useState('')
  const [items, setItems] = useState<FaceIdentity[]>([])
  const [next, setNext] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [open, setOpen] = useState<FaceIdentity | null>(null)

  const flash = (msg: string) => {
    setOk(msg)
    window.setTimeout(() => setOk(''), 5000)
  }

  const load = useCallback(
    async (cursor: string, append: boolean) => {
      setLoading(true)
      const r = await facesApi.list({
        status: status || undefined,
        q: q.trim() || undefined,
        before_id: cursor || undefined,
      })
      setLoading(false)
      if (!r.ok) {
        setError(r.message)
        if (!append) setItems([])
        return
      }
      setError('')
      setItems((prev) => (append ? [...prev, ...(r.data.items || [])] : r.data.items || []))
      setNext(r.data.next_cursor || '')
    },
    [status, q],
  )

  useEffect(() => {
    const t = setTimeout(() => void load('', false), 200)
    return () => clearTimeout(t)
  }, [load])

  const emptyHint = useMemo(() => {
    if (status === FACE_STATUS.review) return 'No faces waiting for review. Clean captures verify themselves.'
    if (status === FACE_STATUS.duplicate) return 'No duplicate-face flags right now.'
    if (status === 0) return 'No face records yet. They appear when someone submits verification.'
    return `No ${faceStatusLabel[status]?.toLowerCase() || ''} faces.`
  }, [status])

  return (
    <div className="faces-page">
      <div className="page-head">
        <h1>Face verification</h1>
        <p>
          Review lookalike matches and flagged captures. Verified faces are account-level — one face, many
          roles — and stay off until you flip Settings → Face verification.
        </p>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <Card>
        <div className="faces-toolbar">
          <div className="faces-tabs" role="tablist">
            {TABS.map((t) => (
              <button
                key={t.value}
                type="button"
                role="tab"
                aria-selected={status === t.value}
                className={`faces-tab${status === t.value ? ' faces-tab--on' : ''}`}
                onClick={() => setStatus(t.value)}
              >
                {t.label}
              </button>
            ))}
          </div>
          <div className="faces-search">
            <Field label="Search" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Username prefix" />
          </div>
        </div>

        {loading && items.length === 0 ? (
          <PageLoader label="Loading faces…" />
        ) : items.length === 0 ? (
          <div className="faces-empty">
            <strong>Nothing in this queue</strong>
            <p className="muted">{emptyHint}</p>
          </div>
        ) : (
          <ul className="faces-list">
            {items.map((f) => {
              const matches = parseMatches(f.matches)
              const best = bestScore(matches)
              return (
                <li key={f.id} className="faces-row">
                  <FaceThumb userId={f.user_id} size={64} />
                  <div className="faces-row-main">
                    <div className="faces-row-top">
                      <Link className="faces-name" to={`/users/${f.user_id}`}>
                        {f.full_name || `@${f.username || f.user_id}`}
                      </Link>
                      <FacePill status={f.status} />
                    </div>
                    <div className="faces-row-meta muted">
                      <span>@{f.username || f.user_id}</span>
                      <span>·</span>
                      <span>Quality {(f.quality * 100).toFixed(0)}%</span>
                      {best != null ? (
                        <>
                          <span>·</span>
                          <span>
                            {matches.length} nearby · best {(best * 100).toFixed(0)}%
                          </span>
                        </>
                      ) : null}
                      <span>·</span>
                      <span>{when(f.created_at)}</span>
                    </div>
                  </div>
                  <div className="faces-row-actions">
                    <Button size="sm" variant="secondary" onClick={() => setOpen(f)}>
                      Review
                    </Button>
                  </div>
                </li>
              )
            })}
          </ul>
        )}

        {next ? (
          <div className="form-actions" style={{ marginTop: 12 }}>
            <Button variant="secondary" loading={loading} onClick={() => void load(next, true)}>
              Load more
            </Button>
          </div>
        ) : null}
      </Card>

      {open ? (
        <ReviewDrawer
          f={open}
          onClose={() => setOpen(null)}
          onDone={(msg) => {
            setOpen(null)
            flash(msg)
            void load('', false)
          }}
        />
      ) : null}
    </div>
  )
}

function ReviewDrawer({ f, onClose, onDone }: { f: FaceIdentity; onClose: () => void; onDone: (msg: string) => void }) {
  const [full, setFull] = useState('')
  const [attempts, setAttempts] = useState<FaceAttempt[]>([])
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [needForce, setNeedForce] = useState(false)
  const matches = parseMatches(f.matches)

  useEffect(() => {
    let alive = true
    void fetchFaceImage(f.user_id, 'full').then((u) => {
      if (alive) setFull(u)
    })
    void facesApi.detail(f.user_id).then((r) => {
      if (alive && r.ok) setAttempts(r.data.attempts || [])
    })
    return () => {
      alive = false
    }
  }, [f.user_id])

  const act = async (kind: 'approve' | 'reject', force = false) => {
    setBusy(kind)
    setError('')
    const r = kind === 'approve' ? await facesApi.approve(f.user_id, force) : await facesApi.reject(f.user_id)
    setBusy('')
    if (!r.ok) {
      if (r.code === 'face_duplicate') {
        setNeedForce(true)
        setError(r.message)
        return
      }
      setError(r.message)
      return
    }
    onDone(kind === 'approve' ? 'Face verified.' : 'Face rejected.')
  }

  return (
    <Drawer title={`@${f.username || f.user_id}`} onClose={onClose}>
      {error ? <div className="err-banner">{error}</div> : null}
      <div className="face-review-hero">
        {full ? (
          <img src={full} alt="" className="face-review-photo" />
        ) : (
          <div className="face-review-photo face-review-photo--empty" />
        )}
        <div>
          <p style={{ margin: 0 }}>
            <FacePill status={f.status} /> · quality {(f.quality * 100).toFixed(0)}%
          </p>
          <p className="muted" style={{ margin: '8px 0 0' }}>
            Model {f.model_version || '—'} · submitted {when(f.created_at)}
          </p>
          <p style={{ margin: '8px 0 0' }}>
            <Link to={`/users/${f.user_id}`}>Open account</Link>
          </p>
        </div>
      </div>

      {matches.length ? (
        <div className="face-review-block">
          <div className="face-review-label">Similar faces</div>
          <ul className="face-match-list">
            {matches.map((m) => (
              <li key={m.user_id}>
                <Link to={`/users/${m.user_id}`}>User {m.user_id}</Link>
                <span className="muted">
                  {' '}
                  · {(m.score * 100).toFixed(0)}% · {faceStatusLabel[m.status] || m.status}
                </span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {attempts.length ? (
        <div className="face-review-block">
          <div className="face-review-label">Recent attempts</div>
          <ul className="face-attempt-list">
            {attempts.slice(0, 8).map((a) => (
              <li key={a.id} className="muted">
                {when(a.created_at)} · {a.outcome || 'processing'}
                {a.reason ? ` — ${a.reason}` : ''}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      <div className="form-actions">
        {needForce ? (
          <Button variant="danger" loading={busy === 'approve'} onClick={() => void act('approve', true)}>
            Approve anyway
          </Button>
        ) : (
          <Button loading={busy === 'approve'} onClick={() => void act('approve')}>
            Approve
          </Button>
        )}
        <Button variant="danger" loading={busy === 'reject'} onClick={() => void act('reject')}>
          Reject
        </Button>
        <Button variant="ghost" onClick={onClose}>
          Close
        </Button>
      </div>
    </Drawer>
  )
}
