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

type Downline = {
  user_id: string
  username: string
  full_name: string
  email?: string
  role_slug: string
  role_name: string
}

type Brief = { id: string; username: string; full_name: string; email?: string }

type ShiftSource = {
  user: Brief
  role_slug: string
  role_name: string
  role_id: number
  downline_count: number
  downlines: Downline[]
}

type ShiftPreview = {
  from: Brief
  to: Brief
  from_role_slug: string
  from_role_name: string
  to_role_slug: string
  to_role_name: string
  mode: string
  downline_count: number
  downlines: Downline[]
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
  const [tab, setTab] = useState<'assign' | 'browse' | 'shift'>('assign')
  const [shiftSeed, setShiftSeed] = useState<string | null>(null)

  const openShift = (userId: string) => {
    setShiftSeed(userId)
    setTab('shift')
  }

  return (
    <div className="ra-page">
      <div className="page-head">
        <h1>Role applications</h1>
        <p>Assign roles, browse holders, or shift a downline to another person.</p>
      </div>
      <div className="tabs">
        <button type="button" className={`tab${tab === 'assign' ? ' is-active' : ''}`} onClick={() => setTab('assign')}>
          Assign
        </button>
        <button type="button" className={`tab${tab === 'browse' ? ' is-active' : ''}`} onClick={() => setTab('browse')}>
          By role
        </button>
        <button
          type="button"
          className={`tab${tab === 'shift' ? ' is-active' : ''}`}
          onClick={() => {
            setShiftSeed(null)
            setTab('shift')
          }}
        >
          Shift
        </button>
      </div>
      {tab === 'assign' ? <AssignPanel onShift={openShift} /> : null}
      {tab === 'browse' ? <BrowsePanel onShift={openShift} /> : null}
      {tab === 'shift' ? <ShiftPanel seedUserId={shiftSeed} /> : null}
    </div>
  )
}

function AssignPanel({ onShift }: { onShift: (id: string) => void }) {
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
                <div style={{ minWidth: 0 }}>
                  <strong>{user.full_name || user.username}</strong>
                  <div className="muted">@{user.username} · id {user.id}</div>
                  {user.email ? <div className="muted">{user.email}</div> : null}
                </div>
                <div className="ra-picked-actions">
                  <Button type="button" size="sm" variant="ghost" onClick={() => onShift(user.id)}>
                    Shift downline
                  </Button>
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
                          <div className="ra-suggest-row">
                            <button
                              type="button"
                              className="ra-suggest-main"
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
                            <Button
                              type="button"
                              size="sm"
                              variant="ghost"
                              onClick={(e) => {
                                e.stopPropagation()
                                setUserOpen(false)
                                onShift(h.id)
                              }}
                            >
                              Shift
                            </Button>
                          </div>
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
              <select style={selectStyle} value={roleSlug} onChange={(e) => setRoleSlug(e.target.value)} required>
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
                              className="ra-suggest-main"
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

function ShiftPanel({ seedUserId }: { seedUserId: string | null }) {
  const [catalog, setCatalog] = useState<Catalog | null>(null)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [busy, setBusy] = useState(false)

  const [searchQ, setSearchQ] = useState('')
  const [hits, setHits] = useState<Hit[]>([])
  const [searchOpen, setSearchOpen] = useState(false)

  const [source, setSource] = useState<ShiftSource | null>(null)
  const [mode, setMode] = useState<'same_role' | 'other_role' | ''>('')
  const [otherRoleSlug, setOtherRoleSlug] = useState('')

  const [destQ, setDestQ] = useState('')
  const [destHits, setDestHits] = useState<Member[]>([])
  const [destOpen, setDestOpen] = useState(false)
  const [dest, setDest] = useState<Member | null>(null)

  const [preview, setPreview] = useState<ShiftPreview | null>(null)

  useEffect(() => {
    void (async () => {
      const r = await get<Catalog>('/v1/rbac/catalog')
      if (r.ok) setCatalog(r.data)
    })()
  }, [])

  const loadSource = useCallback(async (userId: string) => {
    setBusy(true)
    setError('')
    setOk('')
    setPreview(null)
    setMode('')
    setDest(null)
    setOtherRoleSlug('')
    const r = await get<ShiftSource>(`/v1/admin/role-applications/users/${userId}/shift`)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      setSource(null)
      return
    }
    setSource(r.data)
  }, [])

  useEffect(() => {
    if (seedUserId) void loadSource(seedUserId)
  }, [seedUserId, loadSource])

  useEffect(() => {
    const q = searchQ.trim()
    if (source || q.length < 1) {
      setHits([])
      return
    }
    const t = window.setTimeout(() => {
      void (async () => {
        const r = await get<ListResp<Hit>>(`/v1/admin/role-applications/users?q=${encodeURIComponent(q)}&limit=12`)
        if (r.ok) {
          setHits(r.data.items || [])
          setSearchOpen(true)
        }
      })()
    }, 220)
    return () => window.clearTimeout(t)
  }, [searchQ, source])

  const roles = useMemo(() => {
    const list = catalog?.roles || []
    return [...list].sort((a, b) => a.name.localeCompare(b.name))
  }, [catalog])

  const destRoleSlug = mode === 'same_role' ? source?.role_slug || '' : otherRoleSlug
  const destRole = roles.find((r) => r.slug === destRoleSlug)

  useEffect(() => {
    setDest(null)
    setDestQ('')
    setDestHits([])
    setPreview(null)
  }, [mode, otherRoleSlug])

  useEffect(() => {
    if (!destRole || !source) {
      setDestHits([])
      return
    }
    const q = destQ.trim()
    const t = window.setTimeout(() => {
      void (async () => {
        const params = new URLSearchParams({ limit: '40' })
        if (q) params.set('q', q)
        const r = await get<ListResp<Member>>(`/v1/admin/roles/${destRole.id}/members?${params}`)
        if (r.ok) {
          const list = (r.data.items || []).filter((m) => m.user_id !== source.user.id)
          setDestHits(list)
          setDestOpen(true)
        }
      })()
    }, 220)
    return () => window.clearTimeout(t)
  }, [destQ, destRole, source])

  const buildPreview = async () => {
    if (!source || !dest || !destRoleSlug || !mode) return
    setBusy(true)
    setError('')
    const r = await post<ShiftPreview>('/v1/admin/role-applications/shift/preview', {
      from_user_id: source.user.id,
      to_user_id: dest.user_id,
      to_role: destRoleSlug,
      mode,
    })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      setPreview(null)
      return
    }
    setPreview(r.data)
  }

  const confirmShift = async () => {
    if (!source || !dest || !destRoleSlug || !mode) return
    if (!window.confirm(`Move ${source.downline_count} people from @${source.user.username} to @${dest.username}?`)) {
      return
    }
    setBusy(true)
    setError('')
    setOk('')
    const r = await post<ShiftPreview>('/v1/admin/role-applications/shift', {
      from_user_id: source.user.id,
      to_user_id: dest.user_id,
      to_role: destRoleSlug,
      mode,
    })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(
      `Moved ${r.data.downline_count} people to @${r.data.to.username} (${r.data.to_role_name}). They now use the new referral code.`,
    )
    setPreview(null)
    setDest(null)
    setMode('')
    await loadSource(source.user.id)
  }

  return (
    <Card title="Shift downline">
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      {!source ? (
        <div className="ra-suggest">
          <p className="muted" style={{ marginTop: 0 }}>
            Search the person whose downline you want to move (e.g. an Agency with Hosts under them).
          </p>
          <Field
            label="Search current upline"
            value={searchQ}
            onChange={(e) => {
              setSearchQ(e.target.value)
              setSearchOpen(true)
            }}
            onFocus={() => setSearchOpen(true)}
            placeholder="Username, id, email, or name"
            autoComplete="off"
          />
          {searchOpen && hits.length > 0 ? (
            <ul className="ra-suggest-list">
              {hits.map((h) => {
                const L = labelUser(h)
                return (
                  <li key={h.id}>
                    <div className="ra-suggest-row">
                      <button
                        type="button"
                        className="ra-suggest-main"
                        onClick={() => {
                          setSearchQ('')
                          setSearchOpen(false)
                          void loadSource(h.id)
                        }}
                      >
                        <strong>{L.name}</strong>
                        <span className="muted">
                          @{L.username}
                          {L.email ? ` · ${L.email}` : ''}
                        </span>
                      </button>
                      <Button
                        type="button"
                        size="sm"
                        onClick={() => {
                          setSearchQ('')
                          setSearchOpen(false)
                          void loadSource(h.id)
                        }}
                      >
                        Shift
                      </Button>
                    </div>
                  </li>
                )
              })}
            </ul>
          ) : null}
        </div>
      ) : (
        <div className="ra-form">
          <div className="ra-step">
            <div className="ra-step-n">1</div>
            <div className="ra-step-body">
              <div className="ra-step-title">Current upline</div>
              <div className="ra-picked">
                <div style={{ minWidth: 0 }}>
                  <strong>{source.user.full_name || source.user.username}</strong>
                  <div className="muted">
                    @{source.user.username}
                    {source.role_name ? ` · ${source.role_name}` : ''}
                    {` · ${source.downline_count} downline`}
                  </div>
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    setSource(null)
                    setPreview(null)
                    setMode('')
                    setDest(null)
                  }}
                >
                  Change
                </Button>
              </div>
              {source.downline_count === 0 ? (
                <p className="muted" style={{ marginBottom: 0 }}>
                  No downline under this account yet.
                </p>
              ) : (
                <ul className="ra-member-list" style={{ marginTop: 10, maxHeight: 180, overflow: 'auto' }}>
                  {source.downlines.map((d) => (
                    <li key={d.user_id} className="ra-member">
                      <div style={{ minWidth: 0 }}>
                        <div className="ra-member-name">{d.full_name || d.username}</div>
                        <div className="muted ra-member-meta">
                          @{d.username}
                          {d.email ? ` · ${d.email}` : ''} · {d.role_name}
                        </div>
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>

          {source.downline_count > 0 ? (
            <>
              <div className="ra-step">
                <div className="ra-step-n">2</div>
                <div className="ra-step-body">
                  <div className="ra-step-title">Where should they go?</div>
                  <div className="ra-mode-row">
                    <button
                      type="button"
                      className={`ra-mode${mode === 'same_role' ? ' is-active' : ''}`}
                      onClick={() => setMode('same_role')}
                      disabled={!source.role_slug}
                    >
                      Continue with current role
                      <span className="muted">
                        {source.role_name
                          ? `Keep ${source.role_name} — pick another ${source.role_name}`
                          : 'No referring role on this account'}
                      </span>
                    </button>
                    <button
                      type="button"
                      className={`ra-mode${mode === 'other_role' ? ' is-active' : ''}`}
                      onClick={() => setMode('other_role')}
                    >
                      Shift to another role
                      <span className="muted">Pick a different role, then a person who holds it</span>
                    </button>
                  </div>
                </div>
              </div>

              {mode === 'other_role' ? (
                <div className="ra-step">
                  <div className="ra-step-n">3</div>
                  <div className="ra-step-body">
                    <div className="ra-step-title">Destination role</div>
                    <div className="ra-role-chips">
                      {roles
                        .filter((r) => r.slug !== source.role_slug)
                        .map((r) => (
                          <button
                            key={r.id}
                            type="button"
                            className={`ra-chip${otherRoleSlug === r.slug ? ' is-active' : ''}`}
                            onClick={() => setOtherRoleSlug(r.slug)}
                          >
                            {r.name}
                          </button>
                        ))}
                    </div>
                  </div>
                </div>
              ) : null}

              {mode && destRoleSlug ? (
                <div className="ra-step">
                  <div className="ra-step-n">{mode === 'other_role' ? '4' : '3'}</div>
                  <div className="ra-step-body">
                    <div className="ra-step-title">
                      Destination person ({destRole?.name || destRoleSlug})
                    </div>
                    {dest ? (
                      <div className="ra-picked">
                        <div>
                          <strong>{dest.full_name || dest.username}</strong>
                          <div className="muted">
                            @{dest.username}
                            {dest.email ? ` · ${dest.email}` : ''}
                          </div>
                        </div>
                        <Button
                          type="button"
                          size="sm"
                          variant="ghost"
                          onClick={() => {
                            setDest(null)
                            setPreview(null)
                          }}
                        >
                          Change
                        </Button>
                      </div>
                    ) : (
                      <div className="ra-suggest">
                        <Field
                          label="Search"
                          value={destQ}
                          onChange={(e) => setDestQ(e.target.value)}
                          onFocus={() => setDestOpen(true)}
                          placeholder="Username, email, name, id"
                          autoComplete="off"
                        />
                        {destOpen && destHits.length > 0 ? (
                          <ul className="ra-suggest-list">
                            {destHits.map((m) => {
                              const L = labelUser(m)
                              return (
                                <li key={m.user_id}>
                                  <button
                                    type="button"
                                    className="ra-suggest-main"
                                    onClick={() => {
                                      setDest(m)
                                      setDestQ('')
                                      setDestOpen(false)
                                      setPreview(null)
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
              ) : null}

              {dest && !preview ? (
                <div className="form-actions">
                  <Button type="button" loading={busy} onClick={() => void buildPreview()}>
                    Preview move
                  </Button>
                </div>
              ) : null}

              {preview ? (
                <div className="ra-preview">
                  <div className="ra-preview-head">
                    <div>
                      <div className="muted" style={{ fontSize: 12 }}>
                        From
                      </div>
                      <strong>
                        {preview.from.full_name || preview.from.username}
                      </strong>
                      <div className="muted">
                        @{preview.from.username}
                        {preview.from_role_name ? ` · ${preview.from_role_name}` : ''}
                      </div>
                    </div>
                    <div className="ra-preview-arrow" aria-hidden>
                      →
                    </div>
                    <div>
                      <div className="muted" style={{ fontSize: 12 }}>
                        To
                      </div>
                      <strong>{preview.to.full_name || preview.to.username}</strong>
                      <div className="muted">
                        @{preview.to.username} · {preview.to_role_name}
                      </div>
                    </div>
                  </div>
                  <p style={{ margin: '10px 0 8px', fontSize: 13 }}>
                    <strong>{preview.downline_count}</strong> people will leave the previous upline and join under the
                    new referral code
                    {preview.mode === 'same_role'
                      ? ` (still under ${preview.to_role_name})`
                      : ` (now under ${preview.to_role_name})`}
                    .
                  </p>
                  <ul className="ra-member-list" style={{ maxHeight: 200, overflow: 'auto' }}>
                    {preview.downlines.map((d) => (
                      <li key={d.user_id} className="ra-member">
                        <div style={{ minWidth: 0 }}>
                          <div className="ra-member-name">{d.full_name || d.username}</div>
                          <div className="muted ra-member-meta">
                            @{d.username}
                            {d.email ? ` · ${d.email}` : ''} · {d.role_name}
                          </div>
                        </div>
                      </li>
                    ))}
                  </ul>
                  <div className="form-actions" style={{ marginTop: 12 }}>
                    <Button type="button" loading={busy} onClick={() => void confirmShift()}>
                      Continue — shift all
                    </Button>
                    <Button type="button" size="sm" variant="ghost" onClick={() => setPreview(null)} disabled={busy}>
                      Back
                    </Button>
                  </div>
                </div>
              ) : null}
            </>
          ) : null}
        </div>
      )}
    </Card>
  )
}

function BrowsePanel({ onShift }: { onShift: (id: string) => void }) {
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
                    <div className="ra-picked-actions">
                      {m.referral_code ? <code className="ra-code">{m.referral_code}</code> : null}
                      <Button type="button" size="sm" variant="ghost" onClick={() => onShift(m.user_id)}>
                        Shift
                      </Button>
                    </div>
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
