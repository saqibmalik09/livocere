import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import {
  FACE_STATUS,
  faceStatusLabel,
  facesApi,
  fetchFaceImage,
  type FaceAttempt,
  type FaceIdentity,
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

const statusColor: Record<number, string> = {
  1: '#8a5a00',
  2: '#0a7d33',
  3: '#8a5a00',
  4: '#b42318',
  5: '#b42318',
}

function FacePill({ status }: { status: number }) {
  return (
    <span
      className="chip"
      style={{ color: statusColor[status] || '#444', fontWeight: 600 }}
    >
      {faceStatusLabel[status] || status}
    </span>
  )
}

/** Authenticated thumbnail: fetch with the bearer, render the object URL. */
function FaceThumb({ userId, size = 44 }: { userId: string; size?: number }) {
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
      style={{ borderRadius: 8, objectFit: 'cover', background: '#eee' }}
    />
  ) : (
    <div style={{ width: size, height: size, borderRadius: 8, background: '#eee' }} />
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
      const r = await facesApi.list({ status: status || undefined, q: q.trim() || undefined, before_id: cursor || undefined })
      setLoading(false)
      if (!r.ok) {
        setError(r.message)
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

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
      <div className="page-head">
        <h1>Face verification</h1>
        <p>
          Clean captures verify automatically. This queue is only what the engine could not decide: lookalike
          matches, duplicate faces and low-confidence captures.
        </p>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      <Card>
        <div className="org-toolbar">
          <div className="chip-row" style={{ marginTop: 0 }}>
            {TABS.map((t) => (
              <button
                key={t.value}
                type="button"
                className="chip"
                onClick={() => setStatus(t.value)}
                style={{
                  cursor: 'pointer',
                  border: status === t.value ? '1px solid #4f46e5' : '1px solid transparent',
                  fontWeight: status === t.value ? 700 : 400,
                }}
              >
                {t.label}
              </button>
            ))}
          </div>
          <div className="org-toolbar-grow">
            <Field label="Search" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Username prefix" />
          </div>
        </div>
        {loading && items.length === 0 ? (
          <PageLoader label="Loading faces…" />
        ) : items.length === 0 ? (
          <p className="muted" style={{ marginTop: 16 }}>
            Nothing here — clean captures verify themselves.
          </p>
        ) : (
          <div className="table-wrap" style={{ marginTop: 16 }}>
            <table className="table">
              <thead>
                <tr>
                  <th></th>
                  <th>Account</th>
                  <th>Status</th>
                  <th>Quality</th>
                  <th>Nearby faces</th>
                  <th>Submitted</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                {items.map((f) => (
                  <tr key={f.id}>
                    <td>
                      <FaceThumb userId={f.user_id} />
                    </td>
                    <td>
                      <Link to={`/users/${f.user_id}`}>{f.full_name || `@${f.username || f.user_id}`}</Link>
                      <div className="muted">@{f.username || f.user_id}</div>
                    </td>
                    <td>
                      <FacePill status={f.status} />
                    </td>
                    <td>{(f.quality * 100).toFixed(0)}%</td>
                    <td>
                      {f.matches?.length ? (
                        <span className="muted">
                          {f.matches.length} · best {(Math.max(...f.matches.map((m) => m.score)) * 100).toFixed(0)}%
                        </span>
                      ) : (
                        <span className="muted">—</span>
                      )}
                    </td>
                    <td>{when(f.created_at)}</td>
                    <td>
                      <Button size="sm" variant="secondary" onClick={() => setOpen(f)}>
                        Review
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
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
      // The approval-time recheck found another verified account with this
      // face; approving now needs an explicit override.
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
      <div style={{ display: 'flex', gap: 14, alignItems: 'flex-start' }}>
        {full ? (
          <img src={full} alt="" style={{ width: 180, borderRadius: 12, objectFit: 'cover' }} />
        ) : (
          <div style={{ width: 180, height: 180, borderRadius: 12, background: '#eee' }} />
        )}
        <div>
          <p style={{ margin: 0 }}>
            <FacePill status={f.status} /> · quality {(f.quality * 100).toFixed(0)}%
          </p>
          <p className="muted" style={{ margin: '6px 0 0' }}>
            Model {f.model_version} · submitted {when(f.created_at)}
          </p>
          <p style={{ margin: '6px 0 0' }}>
            <Link to={`/users/${f.user_id}`}>Open account</Link>
          </p>
        </div>
      </div>
      {f.matches?.length ? (
        <div>
          <div style={{ fontSize: 13, fontWeight: 700, margin: '12px 0 6px' }}>Similar faces</div>
          {f.matches.map((m) => (
            <p key={m.user_id} style={{ margin: '2px 0' }}>
              <Link to={`/users/${m.user_id}`}>User {m.user_id}</Link>{' '}
              <span className="muted">
                · {(m.score * 100).toFixed(0)}% similar · {faceStatusLabel[m.status] || m.status}
              </span>
            </p>
          ))}
        </div>
      ) : null}
      {attempts.length ? (
        <div>
          <div style={{ fontSize: 13, fontWeight: 700, margin: '12px 0 6px' }}>Recent attempts</div>
          {attempts.slice(0, 8).map((a) => (
            <p key={a.id} style={{ margin: '2px 0' }} className="muted">
              {when(a.created_at)} · {a.outcome || 'processing'}
              {a.reason ? ` — ${a.reason}` : ''}
            </p>
          ))}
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
