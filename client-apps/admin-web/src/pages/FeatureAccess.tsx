import { useCallback, useEffect, useState } from 'react'
import { get, post } from '../lib/api'
import { Button } from '../ui/Button'
import { Card } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

type Feature = { slug: string; title: string; note: string }

type RoleRow = {
  id: number
  slug: string
  title: string
  scope: number
  status: number
  is_system: boolean
  features: Record<string, boolean>
}

type Matrix = { features: Feature[]; roles: RoleRow[] }

type Hit = {
  id: string
  username: string
  full_name: string
  avatar_url: string
}

type UserAccess = Hit & {
  effective: Record<string, boolean>
  overrides: Record<string, 'allow' | 'deny' | 'inherit'>
  from_role: Record<string, boolean>
}

const scopeLabel = (s: number) => (['', 'Platform', 'Live room', 'Agency', 'Country'][s] ?? 'Platform')

/**
 * Who may see Live, go live, use chat and capture the screen — by role, and by
 * single account for exceptions. Roles come from the server catalog, so a role
 * created today is listed here without a deploy.
 */
export function FeatureAccessPage() {
  const [matrix, setMatrix] = useState<Matrix | null>(null)
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const load = useCallback(async () => {
    const r = await get<Matrix>('/v1/admin/feature-access')
    if (!r.ok) {
      setError(r.message)
      return
    }
    setMatrix(r.data)
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const toggleRole = async (role: RoleRow, feature: Feature, allow: boolean) => {
    const key = `${role.slug}:${feature.slug}`
    setBusy(key)
    setError('')
    setOk('')
    const r = await post(`/v1/admin/feature-access/roles`, {
      role: role.slug,
      feature: feature.slug,
      allow,
    })
    setBusy('')
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(`${feature.title}: ${allow ? 'allowed' : 'removed'} for ${role.title}.`)
    await load()
  }

  if (!matrix) {
    return error ? <div className="err-banner">{error}</div> : <PageLoader label="Loading feature access…" />
  }

  return (
    <div className="rates-page">
      <div className="page-head">
        <h1>Feature access</h1>
        <p>
          Which roles can see Live, go live, use chat and capture the screen. A plain user holds none of
          these until a role — or a single account below — says otherwise. Changes reach phones
          immediately; nobody has to sign out or reopen the app.
        </p>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <Card>
        <header style={{ marginBottom: 12 }}>
          <h2 style={{ margin: 0, fontSize: 16 }}>By role</h2>
          <p className="muted" style={{ margin: '4px 0 0', fontSize: 13 }}>
            Every active role on the platform. Ticking a feature adds that one permission to the role and
            leaves the rest of its set alone.
          </p>
        </header>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Role</th>
                {matrix.features.map((f) => (
                  <th key={f.slug} title={f.note}>
                    {f.title}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {matrix.roles.map((role) => (
                <tr key={role.id}>
                  <td>
                    <strong>{role.title}</strong>
                    <div className="muted" style={{ fontSize: 12 }}>
                      {role.slug} · {scopeLabel(role.scope)}
                      {role.is_system ? ' · system' : ''}
                    </div>
                  </td>
                  {matrix.features.map((f) => {
                    const on = role.features[f.slug]
                    const key = `${role.slug}:${f.slug}`
                    return (
                      <td key={f.slug}>
                        <Button
                          size="sm"
                          variant={on ? 'primary' : 'secondary'}
                          loading={busy === key}
                          onClick={() => void toggleRole(role, f, !on)}
                        >
                          {on ? 'Allowed' : 'Off'}
                        </Button>
                      </td>
                    )
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>

      <UserOverrides
        features={matrix.features}
        onError={setError}
        onOk={setOk}
      />
    </div>
  )
}

/**
 * The exception path: search one account and allow or revoke a feature just for
 * them. Revoke outranks any role they hold; "Role decides" drops the override.
 */
function UserOverrides({
  features,
  onError,
  onOk,
}: {
  features: Feature[]
  onError: (m: string) => void
  onOk: (m: string) => void
}) {
  const [query, setQuery] = useState('')
  const [hits, setHits] = useState<Hit[]>([])
  const [searching, setSearching] = useState(false)
  const [searched, setSearched] = useState(false)
  const [picked, setPicked] = useState<UserAccess | null>(null)
  const [busy, setBusy] = useState('')

  const search = async () => {
    const q = query.trim()
    if (!q) return
    setSearching(true)
    setSearched(false)
    const r = await get<{ items: Hit[] }>(`/v1/mod/users?q=${encodeURIComponent(q)}&limit=8`)
    setSearching(false)
    setSearched(true)
    if (!r.ok) {
      onError(r.message)
      setHits([])
      return
    }
    setHits(r.data.items || [])
  }

  const open = useCallback(async (id: string) => {
    const r = await get<UserAccess>(`/v1/admin/feature-access/users/${id}`)
    if (!r.ok) {
      onError(r.message)
      return
    }
    setPicked(r.data)
  }, [onError])

  const setMode = async (feature: Feature, mode: 'allow' | 'revoke' | 'inherit') => {
    if (!picked) return
    setBusy(feature.slug)
    onError('')
    onOk('')
    const r = await post(`/v1/admin/feature-access/users/${picked.id}`, { feature: feature.slug, mode })
    setBusy('')
    if (!r.ok) {
      onError(r.message)
      return
    }
    onOk(`${feature.title}: ${r.message}`)
    await open(picked.id)
  }

  return (
    <Card>
      <header style={{ marginBottom: 12 }}>
        <h2 style={{ margin: 0, fontSize: 16 }}>One account</h2>
        <p className="muted" style={{ margin: '4px 0 0', fontSize: 13 }}>
          Search a user id, username or name to allow a feature their role does not carry — or to revoke
          one their role does. Revoke always wins.
        </p>
      </header>

      <div style={{ display: 'flex', gap: 8, marginBottom: 12, maxWidth: 480 }}>
        <input
          className="accounts-search-input"
          placeholder="User id, @username or name"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') void search()
          }}
        />
        <Button size="sm" loading={searching} onClick={() => void search()}>
          Search
        </Button>
      </div>

      {searched && hits.length === 0 ? <p className="muted">No accounts match that.</p> : null}

      {hits.length > 0 ? (
        <div className="accounts-devices" style={{ marginBottom: 12 }}>
          {hits.map((h) => (
            <div key={h.id} className="accounts-device">
              <div>
                <strong>{h.full_name || `@${h.username}`}</strong>
                <div className="muted">
                  @{h.username} · {h.id}
                </div>
              </div>
              <Button
                size="sm"
                variant={picked?.id === h.id ? 'primary' : 'secondary'}
                onClick={() => void open(h.id)}
              >
                {picked?.id === h.id ? 'Open' : 'Manage'}
              </Button>
            </div>
          ))}
        </div>
      ) : null}

      {picked ? (
        <div>
          <h3 style={{ margin: '0 0 8px', fontSize: 14 }}>
            {picked.full_name || `@${picked.username}`}{' '}
            <span className="muted" style={{ fontWeight: 400 }}>
              @{picked.username} · {picked.id}
            </span>
          </h3>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Feature</th>
                  <th>Now</th>
                  <th>This account</th>
                </tr>
              </thead>
              <tbody>
                {features.map((f) => {
                  const mode = picked.overrides[f.slug] || 'inherit'
                  const on = picked.effective[f.slug]
                  return (
                    <tr key={f.slug}>
                      <td>
                        <strong>{f.title}</strong>
                        <div className="muted" style={{ fontSize: 12 }}>
                          {f.note}
                        </div>
                      </td>
                      <td>
                        <span className={`status-pill ${on ? 'on' : 'off'}`}>{on ? 'Allowed' : 'Blocked'}</span>
                        <div className="muted" style={{ fontSize: 12, marginTop: 4 }}>
                          {mode === 'allow'
                            ? 'allowed here'
                            : mode === 'deny'
                              ? 'revoked here'
                              : picked.from_role[f.slug]
                                ? 'from their role'
                                : 'no role grants it'}
                        </div>
                      </td>
                      <td>
                        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                          <Button
                            size="sm"
                            variant={mode === 'allow' ? 'primary' : 'secondary'}
                            loading={busy === f.slug}
                            onClick={() => void setMode(f, 'allow')}
                          >
                            Allow
                          </Button>
                          <Button
                            size="sm"
                            variant={mode === 'deny' ? 'danger' : 'secondary'}
                            loading={busy === f.slug}
                            onClick={() => void setMode(f, 'revoke')}
                          >
                            Revoke
                          </Button>
                          <Button
                            size="sm"
                            variant={mode === 'inherit' ? 'primary' : 'ghost'}
                            loading={busy === f.slug}
                            onClick={() => void setMode(f, 'inherit')}
                          >
                            Role decides
                          </Button>
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </div>
      ) : null}
    </Card>
  )
}
