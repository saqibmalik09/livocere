import { useCallback, useEffect, useMemo, useState, type CSSProperties, type FormEvent } from 'react'
import { get, post } from '../lib/api'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import type { Catalog, Role } from './Roles'

type Hit = {
  id: string
  username: string
  full_name: string
  email?: string
  avatar_url?: string
  role_slugs?: string[]
  role_names?: string[]
}

type Member = {
  user_id: string
  username: string
  full_name: string
  email?: string
  referral_code?: string
}

type ListResp<T> = { items: T[] }

const selectStyle: CSSProperties = {
  height: 40,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 10px',
  background: 'var(--surface)',
  fontSize: 14,
  width: '100%',
}

function labelUser(u: { username: string; full_name?: string; email?: string; id?: string; user_id?: string }) {
  const name = u.full_name?.trim() || u.username
  const id = u.id || u.user_id
  return { name, username: u.username, email: u.email || '', id }
}

export function RoleApplicationsPage() {
  const [tab, setTab] = useState<'assign' | 'browse'>('assign')
  return (
    <div className="ra-page">
      <div className="page-head">
        <h1>Role applications</h1>
        <p>Assign a role to someone, pick who they report to, or browse who already holds each role.</p>
      </div>
      <div className="tabs">
        <button type="button" className={`tab${tab === 'assign' ? ' is-active' : ''}`} onClick={() => setTab('assign')}>
          Assign
        </button>
        <button type="button" className={`tab${tab === 'browse' ? ' is-active' : ''}`} onClick={() => setTab('browse')}>
          By role
        </button>
      </div>
      {tab === 'assign' ? <AssignPanel /> : <BrowsePanel />}
    </div>
  )
}

function AssignPanel() {
  const [catalog, setCatalog] = useState<Catalog | null>(null)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [busy, setBusy] = useState(false)

  const [userQ, setUserQ] = useState('')
  const [userHits, setUserHits] = useState<Hit[]>([])
  const [userOpen, setUserOpen] = useState(false)
  const [user, setUser] = useState<Hit | null>(null)

  const [roleSlug, setRoleSlug] = useState('')

  const [uplineQ, setUplineQ] = useState('')
  const [uplineHits, setUplineHits] = useState<Member[]>([])
  const [uplineOpen, setUplineOpen] = useState(false)
  const [upline, setUpline] = useState<Member | null>(null)

  useEffect(() => {
    void (async () => {
      const r = await get<Catalog>('/v1/rbac/catalog')
      if (r.ok) setCatalog(r.data)
      else setError(r.message)
    })()
  }, [])

  const roles = useMemo(() => {
    const list = catalog?.roles || []
    return [...list].sort((a, b) => a.name.localeCompare(b.name))
  }, [catalog])

  const selectedRole: Role | undefined = roles.find((r) => r.slug === roleSlug)
  const parentRole = useMemo(() => {
    if (!selectedRole?.parent_role_id || !catalog) return null
    return catalog.roles.find((r) => Number(r.id) === Number(selectedRole.parent_role_id)) || null
  }, [selectedRole, catalog])

  useEffect(() => {
    setUpline(null)
    setUplineQ('')
    setUplineHits([])
  }, [roleSlug])

  useEffect(() => {
    const q = userQ.trim()
    if (user || q.length < 1) {
      setUserHits([])
      return
    }
    const t = window.setTimeout(() => {
      void (async () => {
        const r = await get<ListResp<Hit>>(`/v1/admin/role-applications/users?q=${encodeURIComponent(q)}&limit=12`)
        if (r.ok) {
          setUserHits(r.data.items || [])
          setUserOpen(true)
        }
      })()
    }, 220)
    return () => window.clearTimeout(t)
  }, [userQ, user])

  useEffect(() => {
    if (!parentRole) {
      setUplineHits([])
      return
    }
    const q = uplineQ.trim()
    const t = window.setTimeout(() => {
      void (async () => {
        const params = new URLSearchParams({ limit: '30' })
        if (q) params.set('q', q)
        const r = await get<ListResp<Member>>(`/v1/admin/roles/${parentRole.id}/members?${params}`)
        if (r.ok) {
          setUplineHits(r.data.items || [])
          if (q || !upline) setUplineOpen(true)
        }
      })()
    }, 220)
    return () => window.clearTimeout(t)
  }, [uplineQ, parentRole, upline])

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (!user) {
      setError('Search and select the account first.')
      return
    }
    if (!roleSlug) {
      setError('Choose a role.')
      return
    }
    if (parentRole && !upline) {
      setError(`Select who this ${selectedRole?.name || 'role'} works under (${parentRole.name}).`)
      return
    }
    setBusy(true)
    setError('')
    setOk('')
    const r = await post('/v1/admin/role-applications', {
      user_id: user.id,
      role: roleSlug,
      upline_user_id: upline?.user_id || undefined,
    })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(
      parentRole && upline
        ? `Assigned ${selectedRole?.name} to @${user.username}, under @${upline.username}.`
        : `Assigned ${selectedRole?.name} to @${user.username}.`,
    )
  }

  if (!catalog) return <PageLoader label="Loading roles…" />

  return (
    <Card title="Assign a role">
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <form className="ra-form" onSubmit={(e) => void onSubmit(e)}>
        <div className="ra-step">
          <div className="ra-step-n">1</div>
          <div className="ra-step-body">
            <div className="ra-step-title">Who gets the role?</div>
            {user ? (
              <div className="ra-picked">
                <div>
                  <strong>{user.full_name || user.username}</strong>
                  <div className="muted">@{user.username} · id {user.id}</div>
                  {user.email ? <div className="muted">{user.email}</div> : null}
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    setUser(null)
                    setUserQ('')
                  }}
                >
                  Change
                </Button>
              </div>
            ) : (
              <div className="ra-suggest">
                <Field
                  label="Search user"
                  value={userQ}
                  onChange={(e) => {
                    setUserQ(e.target.value)
                    setUserOpen(true)
                  }}
                  onFocus={() => setUserOpen(true)}
                  placeholder="Username, id, email, or name"
                  autoComplete="off"
                />
                {userOpen && userHits.length > 0 ? (
                  <ul className="ra-suggest-list">
                    {userHits.map((h) => {
                      const L = labelUser(h)
                      return (
                        <li key={h.id}>
                          <button
                            type="button"
                            onClick={() => {
                              setUser(h)
                              setUserQ('')
                              setUserOpen(false)
                            }}
                          >
                            <strong>{L.name}</strong>
                            <span className="muted">
                              @{L.username}
                              {L.email ? ` · ${L.email}` : ''}
                            </span>
                          </button>
                        </li>
                      )
                    })}
                  </ul>
                ) : null}
              </div>
            )}
          </div>
        </div>

        <div className="ra-step">
          <div className="ra-step-n">2</div>
          <div className="ra-step-body">
            <div className="ra-step-title">Which role?</div>
            <label className="field-label">
              Role
              <select
                style={selectStyle}
                value={roleSlug}
                onChange={(e) => setRoleSlug(e.target.value)}
                required
              >
                <option value="">Choose…</option>
                {roles.map((r) => (
                  <option key={r.id} value={r.slug}>
                    {r.name} ({r.slug})
                  </option>
                ))}
              </select>
            </label>
            {parentRole ? (
              <p className="muted" style={{ margin: '8px 0 0', fontSize: 13 }}>
                This role reports to <strong>{parentRole.name}</strong> — pick that person next.
              </p>
            ) : selectedRole ? (
              <p className="muted" style={{ margin: '8px 0 0', fontSize: 13 }}>
                No upline required for this role.
              </p>
            ) : null}
          </div>
        </div>

        {parentRole ? (
          <div className="ra-step">
            <div className="ra-step-n">3</div>
            <div className="ra-step-body">
              <div className="ra-step-title">Works under ({parentRole.name})</div>
              {upline ? (
                <div className="ra-picked">
                  <div>
                    <strong>{upline.full_name || upline.username}</strong>
                    <div className="muted">
                      @{upline.username}
                      {upline.email ? ` · ${upline.email}` : ''}
                    </div>
                  </div>
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    onClick={() => {
                      setUpline(null)
                      setUplineQ('')
                    }}
                  >
                    Change
                  </Button>
                </div>
              ) : (
                <div className="ra-suggest">
                  <Field
                    label={`Search ${parentRole.name}`}
                    value={uplineQ}
                    onChange={(e) => {
                      setUplineQ(e.target.value)
                      setUplineOpen(true)
                    }}
                    onFocus={() => setUplineOpen(true)}
                    placeholder="Username, email, name, or id"
                    autoComplete="off"
                  />
                  {uplineOpen && uplineHits.length > 0 ? (
                    <ul className="ra-suggest-list">
                      {uplineHits.map((m) => {
                        const L = labelUser(m)
                        return (
                          <li key={m.user_id}>
                            <button
                              type="button"
                              onClick={() => {
                                setUpline(m)
                                setUplineQ('')
                                setUplineOpen(false)
                              }}
                            >
                              <strong>{L.name}</strong>
                              <span className="muted">
                                @{L.username}
                                {L.email ? ` · ${L.email}` : ''}
                              </span>
                            </button>
                          </li>
                        )
                      })}
                    </ul>
                  ) : uplineOpen && uplineQ.trim() ? (
                    <p className="muted" style={{ marginTop: 8, fontSize: 13 }}>
                      No {parentRole.name} matches.
                    </p>
                  ) : null}
                </div>
              )}
            </div>
          </div>
        ) : null}

        <div className="form-actions">
          <Button type="submit" loading={busy} disabled={!user || !roleSlug || (!!parentRole && !upline)}>
            Assign role
          </Button>
        </div>
      </form>
    </Card>
  )
}

function BrowsePanel() {
  const [catalog, setCatalog] = useState<Catalog | null>(null)
  const [roleId, setRoleId] = useState('')
  const [q, setQ] = useState('')
  const [query, setQuery] = useState('')
  const [members, setMembers] = useState<Member[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    void (async () => {
      const r = await get<Catalog>('/v1/rbac/catalog')
      if (r.ok) setCatalog(r.data)
      else setError(r.message)
    })()
  }, [])

  const roles = useMemo(() => {
    const list = catalog?.roles || []
    return [...list].sort((a, b) => a.name.localeCompare(b.name))
  }, [catalog])

  const selected = roles.find((r) => String(r.id) === roleId)

  const loadMembers = useCallback(async () => {
    if (!roleId) {
      setMembers([])
      return
    }
    setLoading(true)
    setError('')
    const params = new URLSearchParams({ limit: '80' })
    if (query) params.set('q', query)
    const r = await get<ListResp<Member>>(`/v1/admin/roles/${roleId}/members?${params}`)
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setMembers(r.data.items || [])
  }, [roleId, query])

  useEffect(() => {
    void loadMembers()
  }, [loadMembers])

  if (!catalog) return <PageLoader label="Loading roles…" />

  return (
    <div className="ra-browse">
      <Card title="Roles">
        <div className="ra-role-chips">
          {roles.map((r) => (
            <button
              key={r.id}
              type="button"
              className={`ra-chip${String(r.id) === roleId ? ' is-active' : ''}`}
              onClick={() => {
                setRoleId(String(r.id))
                setQ('')
                setQuery('')
              }}
            >
              {r.name}
            </button>
          ))}
        </div>
      </Card>

      <Card title={selected ? `People · ${selected.name}` : 'People in role'}>
        {error ? <div className="err-banner">{error}</div> : null}
        {!roleId ? (
          <p className="muted" style={{ margin: 0 }}>
            Tap a role above to see who holds it.
          </p>
        ) : (
          <>
            <form
              className="filters filters-compact"
              onSubmit={(e) => {
                e.preventDefault()
                setQuery(q.trim())
              }}
              style={{ marginBottom: 12 }}
            >
              <Field
                label="Search in role"
                value={q}
                onChange={(e) => setQ(e.target.value)}
                placeholder="Username, email, name, id"
              />
              <Button type="submit" size="sm">
                Search
              </Button>
            </form>
            {loading ? (
              <PageLoader label="Loading…" />
            ) : members.length === 0 ? (
              <p className="muted">No one in this role{query ? ' matches that search' : ' yet'}.</p>
            ) : (
              <ul className="ra-member-list">
                {members.map((m) => (
                  <li key={m.user_id} className="ra-member">
                    <div style={{ minWidth: 0 }}>
                      <div className="ra-member-name">{m.full_name || m.username}</div>
                      <div className="muted ra-member-meta">
                        @{m.username}
                        {m.email ? ` · ${m.email}` : ''}
                        <span> · id {m.user_id}</span>
                      </div>
                    </div>
                    {m.referral_code ? <code className="ra-code">{m.referral_code}</code> : null}
                  </li>
                ))}
              </ul>
            )}
          </>
        )}
      </Card>
    </div>
  )
}
