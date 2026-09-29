import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { get, post } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Field, TextArea } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import type { Catalog, Role } from './Roles'

type Audience = 'all' | 'users' | 'roles'

type Person = {
  id: string
  username: string
  full_name: string
  avatar_url: string
  email?: string
  status?: number
}

type Job = {
  id: string
  title: string
  body: string
  audience: Audience
  status: number
  total: number
  sent: number
  failed: number
  skipped: number
  created_at: string
}

function jobStatus(s: number) {
  if (s === 1) return 'Queued'
  if (s === 2) return 'Sending'
  if (s === 3) return 'Done'
  return 'Failed'
}

function audienceLabel(a: string) {
  if (a === 'users') return 'Selected users'
  if (a === 'roles') return 'Selected roles'
  return 'All users'
}

function Face({ url, name }: { url: string; name: string }) {
  const { mediaBase } = useAuth()
  const src = mediaUrl(mediaBase, url)
  if (src) return <img src={src} alt="" className="accounts-suggest-av" loading="lazy" />
  return (
    <span className="accounts-suggest-av accounts-suggest-av--letter">{(name || '?').slice(0, 1).toUpperCase()}</span>
  )
}

export function NotificationsPage() {
  const { id } = useParams()
  if (id) return <NotificationJobPage id={id} />
  return <NotificationsHome />
}

function NotificationsHome() {
  const navigate = useNavigate()
  const [jobs, setJobs] = useState<Job[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [busy, setBusy] = useState(false)
  const [step, setStep] = useState<1 | 2>(1)
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [audience, setAudience] = useState<Audience>('all')
  const [picked, setPicked] = useState<Person[]>([])
  const [roles, setRoles] = useState<Role[]>([])
  const [roleIds, setRoleIds] = useState<Set<number>>(new Set())
  const [previewCount, setPreviewCount] = useState(0)
  const [previewItems, setPreviewItems] = useState<Person[]>([])
  const [q, setQ] = useState('')
  const [hits, setHits] = useState<Person[]>([])
  const [open, setOpen] = useState(false)
  const wrapRef = useRef<HTMLDivElement>(null)
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  const loadJobs = useCallback(async () => {
    const r = await get<{ items: Job[] }>('/v1/admin/push/jobs?limit=30')
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setJobs(r.data.items || [])
  }, [])

  useEffect(() => {
    void loadJobs()
    void get<Catalog>('/v1/rbac/catalog').then((r) => {
      if (r.ok) setRoles(r.data.roles || [])
    })
  }, [loadJobs])

  useEffect(() => {
    if (debounceRef.current) clearTimeout(debounceRef.current)
    debounceRef.current = setTimeout(() => {
      const t = q.trim()
      if (!t) {
        setHits([])
        return
      }
      void get<{ items: Person[] }>(`/v1/admin/users/search?q=${encodeURIComponent(t)}&limit=8`).then((r) => {
        if (r.ok) {
          setHits(r.data.items || [])
          setOpen(true)
        }
      })
    }, 220)
    return () => {
      if (debounceRef.current) clearTimeout(debounceRef.current)
    }
  }, [q])

  useEffect(() => {
    const onDoc = (e: MouseEvent) => {
      if (!wrapRef.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDoc)
    return () => document.removeEventListener('mousedown', onDoc)
  }, [])

  const payload = () => ({
    title: title.trim(),
    body: body.trim(),
    audience,
    user_ids: audience === 'users' ? picked.map((p) => p.id) : [],
    role_ids: audience === 'roles' ? [...roleIds] : [],
  })

  const goNext = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    const r = await post<{ count: number; items: Person[] }>('/v1/admin/push/jobs/preview', payload())
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setPreviewCount(r.data.count || 0)
    setPreviewItems(r.data.items || [])
    setStep(2)
  }

  const send = async () => {
    setBusy(true)
    setError('')
    setOk('')
    const r = await post<Job>('/v1/admin/push/jobs', payload())
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    navigate(`/notifications/${r.data.id}`)
  }

  const addPerson = (p: Person) => {
    setPicked((prev) => (prev.some((x) => x.id === p.id) ? prev : [...prev, p]))
    setQ('')
    setHits([])
    setOpen(false)
  }

  if (loading) return <PageLoader label="Loading notifications…" />

  return (
    <div className="notify-page">
      <div className="page-head">
        <h1>Notifications</h1>
        <p>Push a title and message. Sending stays in the background.</p>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      {step === 1 ? (
        <form className="notify-compose" onSubmit={(e) => void goNext(e)}>
          <Field label="Title" value={title} onChange={(e) => setTitle(e.target.value)} maxLength={80} required />
          <TextArea
            label="Message"
            value={body}
            onChange={(e) => setBody(e.target.value)}
            maxLength={240}
            required
            style={{ minHeight: 72 }}
          />
          <fieldset className="notify-audience">
            <legend>Send to</legend>
            <label>
              <input type="radio" name="aud" checked={audience === 'all'} onChange={() => setAudience('all')} /> All users
              with a push token
            </label>
            <label>
              <input type="radio" name="aud" checked={audience === 'users'} onChange={() => setAudience('users')} /> Selected
              users
            </label>
            <label>
              <input type="radio" name="aud" checked={audience === 'roles'} onChange={() => setAudience('roles')} /> Selected
              roles
            </label>
          </fieldset>

          {audience === 'users' ? (
            <div>
              <div className="accounts-search" ref={wrapRef}>
                <label className="field-label" style={{ width: '100%' }}>
                  Add people
                  <div className="accounts-search-row">
                    <input
                      className="accounts-search-input"
                      value={q}
                      onChange={(e) => {
                        setQ(e.target.value)
                        setOpen(true)
                      }}
                      placeholder="Username, email, phone, or name…"
                      autoComplete="off"
                    />
                  </div>
                </label>
                {open && hits.length > 0 ? (
                  <ul className="accounts-suggest" role="listbox">
                    {hits.map((s) => (
                      <li key={s.id}>
                        <button type="button" className="accounts-suggest-item" onClick={() => addPerson(s)}>
                          <Face url={s.avatar_url} name={s.full_name || s.username} />
                          <span className="accounts-suggest-text">
                            <strong>@{s.username}</strong>
                            <span className="muted">{s.full_name || '—'}</span>
                          </span>
                        </button>
                      </li>
                    ))}
                  </ul>
                ) : null}
              </div>
              <ul className="notify-chips">
                {picked.map((p) => (
                  <li key={p.id}>
                    @{p.username}
                    <button type="button" onClick={() => setPicked((prev) => prev.filter((x) => x.id !== p.id))}>
                      ×
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}

          {audience === 'roles' ? (
            <div className="notify-roles">
              {roles.map((role) => (
                <label key={role.id}>
                  <input
                    type="checkbox"
                    checked={roleIds.has(role.id)}
                    onChange={() => {
                      setRoleIds((prev) => {
                        const next = new Set(prev)
                        if (next.has(role.id)) next.delete(role.id)
                        else next.add(role.id)
                        return next
                      })
                    }}
                  />
                  {role.name}
                </label>
              ))}
            </div>
          ) : null}

          <div className="form-actions">
            <Button type="submit" size="sm" loading={busy}>
              Next
            </Button>
          </div>
        </form>
      ) : (
        <div className="notify-compose">
          <p className="notify-review">
            <strong>{title}</strong>
            <span>{body}</span>
            <em>
              {audienceLabel(audience)} · {previewCount.toLocaleString()} people
            </em>
          </p>
          <ul className="notify-people">
            {previewItems.map((p) => (
              <li key={p.id}>
                <Face url={p.avatar_url} name={p.full_name || p.username} />
                <span>
                  <strong>@{p.username}</strong>
                  {p.full_name ? ` · ${p.full_name}` : ''}
                </span>
              </li>
            ))}
          </ul>
          {previewCount > previewItems.length ? (
            <p className="muted" style={{ fontSize: 12, margin: 0 }}>
              Showing first {previewItems.length}. The rest send the same way.
            </p>
          ) : null}
          <div className="form-actions">
            <Button type="button" size="sm" variant="ghost" onClick={() => setStep(1)} disabled={busy}>
              Back
            </Button>
            <Button type="button" size="sm" loading={busy} onClick={() => void send()} disabled={previewCount === 0}>
              Send
            </Button>
          </div>
        </div>
      )}

      <h2 className="notify-h2">Recent</h2>
      <div className="table-wrap">
        <table className="data-table">
          <thead>
            <tr>
              <th>Title</th>
              <th>To</th>
              <th>Status</th>
              <th className="num">Sent</th>
            </tr>
          </thead>
          <tbody>
            {jobs.length === 0 ? (
              <tr>
                <td colSpan={4} className="muted">
                  None yet.
                </td>
              </tr>
            ) : (
              jobs.map((j) => (
                <tr key={j.id} className="is-click" onClick={() => navigate(`/notifications/${j.id}`)}>
                  <td>{j.title}</td>
                  <td>{audienceLabel(j.audience)}</td>
                  <td>{jobStatus(j.status)}</td>
                  <td className="num">
                    {j.sent.toLocaleString()} / {j.total.toLocaleString()}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </div>
  )
}

function NotificationJobPage({ id }: { id: string }) {
  const navigate = useNavigate()
  const [job, setJob] = useState<Job | null>(null)
  const [pending, setPending] = useState<Person[]>([])
  const [sent, setSent] = useState<Person[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [moreP, setMoreP] = useState('')
  const [moreS, setMoreS] = useState('')
  const [tab, setTab] = useState<'pending' | 'sent'>('pending')

  const loadJob = useCallback(async () => {
    const r = await get<Job>(`/v1/admin/push/jobs/${id}`)
    if (!r.ok) {
      setError(r.message)
      setLoading(false)
      return
    }
    setJob(r.data)
    setLoading(false)
  }, [id])

  const loadList = useCallback(
    async (status: 'pending' | 'sent', after: string, append: boolean) => {
      const params = new URLSearchParams({ status, limit: '40' })
      if (after) params.set('after_id', after)
      const r = await get<{ items: Person[]; next_cursor?: string }>(
        `/v1/admin/push/jobs/${id}/recipients?${params}`,
      )
      if (!r.ok) return
      const items = r.data.items || []
      if (status === 'pending') {
        setPending((prev) => (append ? [...prev, ...items] : items))
        setMoreP(items.length >= 40 ? r.data.next_cursor || '' : '')
      } else {
        setSent((prev) => (append ? [...prev, ...items] : items))
        setMoreS(items.length >= 40 ? r.data.next_cursor || '' : '')
      }
    },
    [id],
  )

  useEffect(() => {
    void loadJob()
    void loadList('pending', '', false)
    void loadList('sent', '', false)
  }, [loadJob, loadList])

  useEffect(() => {
    if (!job || (job.status !== 1 && job.status !== 2)) return
    const t = setInterval(() => {
      void loadJob()
      void loadList('pending', '', false)
      void loadList('sent', '', false)
    }, 2000)
    return () => clearInterval(t)
  }, [job, loadJob, loadList])

  if (loading) return <PageLoader label="Loading…" />
  if (!job) {
    return (
      <div className="notify-page">
        <div className="err-banner">{error || 'Not found.'}</div>
        <Button size="sm" variant="ghost" onClick={() => navigate('/notifications')}>
          Back
        </Button>
      </div>
    )
  }

  const rows = tab === 'pending' ? pending : sent
  const more = tab === 'pending' ? moreP : moreS

  return (
    <div className="notify-page">
      <div className="page-head">
        <button type="button" className="muted" style={{ fontSize: 13, fontWeight: 600 }} onClick={() => navigate('/notifications')}>
          ← Notifications
        </button>
        <h1>{job.title}</h1>
        <p>
          {job.body} · {audienceLabel(job.audience)} · {jobStatus(job.status)}
        </p>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}

      <div className="notify-progress">
        <span>
          Sent {job.sent.toLocaleString()} · pending {(job.total - job.sent - job.failed - job.skipped).toLocaleString()} ·
          skipped {job.skipped.toLocaleString()} · failed {job.failed.toLocaleString()} · total {job.total.toLocaleString()}
        </span>
      </div>

      <div className="notify-tabs">
        <button type="button" className={tab === 'pending' ? 'is-on' : ''} onClick={() => setTab('pending')}>
          Pending
        </button>
        <button type="button" className={tab === 'sent' ? 'is-on' : ''} onClick={() => setTab('sent')}>
          Sent
        </button>
      </div>

      <ul className="notify-people">
        {rows.length === 0 ? (
          <li className="muted">{tab === 'pending' ? 'Nobody waiting.' : 'Nobody sent yet.'}</li>
        ) : (
          rows.map((p) => (
            <li key={p.id}>
              <Face url={p.avatar_url} name={p.full_name || p.username} />
              <span>
                <strong>@{p.username}</strong>
                {p.full_name ? ` · ${p.full_name}` : ''}
              </span>
            </li>
          ))
        )}
      </ul>
      {more ? (
        <Button size="sm" variant="ghost" onClick={() => void loadList(tab, more, true)}>
          More
        </Button>
      ) : null}
    </div>
  )
}
