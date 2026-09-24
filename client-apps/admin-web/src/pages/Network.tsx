import { useCallback, useEffect, useState } from 'react'
import { get } from '../lib/api'
import { Card } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

type Code = {
  code: string
  role_id: number
  role_slug: string
  role_name: string
}

type Downline = {
  user_id: string
  username: string
  full_name: string
  role_id: number
  role_slug: string
  role_name: string
  joined_at: string
}

export function NetworkPage() {
  const [codes, setCodes] = useState<Code[]>([])
  const [downline, setDownline] = useState<Downline[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  const load = useCallback(async () => {
    setLoading(true)
    const [c, d] = await Promise.all([
      get<{ codes: Code[] }>('/v1/rbac/me/codes'),
      get<{ items: Downline[] }>('/v1/rbac/me/downline'),
    ])
    setLoading(false)
    if (!c.ok) {
      setError(c.message)
      return
    }
    setCodes(c.data.codes || [])
    if (d.ok) {
      setDownline(d.data.items || [])
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  if (loading) return <PageLoader label="Loading network…" />

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
      <div className="page-head">
        <h1>My network</h1>
        <p>
          Share your referral code with people who should join under you. Anyone who signs up with your code appears in
          your downline list.
        </p>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}

      <Card title="Your referral codes">
        {codes.length === 0 ? (
          <p className="muted" style={{ margin: 0 }}>
            You do not have a referral code yet. Codes appear when your role is allowed to invite lower roles.
          </p>
        ) : (
          <div className="role-list">
            {codes.map((c) => (
              <div key={`${c.role_id}-${c.code}`} className="role-row" style={{ cursor: 'default' }}>
                <div>
                  <div className="role-row-title">
                    <code style={{ fontSize: 18, letterSpacing: 2 }}>{c.code}</code>
                  </div>
                  <div className="role-row-meta">
                    For role {c.role_name || c.role_slug} — share with the roles your admin configured
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Card title="People under you">
        {downline.length === 0 ? (
          <p className="muted" style={{ margin: 0 }}>
            No one has joined under your code yet.
          </p>
        ) : (
          <div style={{ overflowX: 'auto' }}>
            <table className="table">
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Username</th>
                  <th>Role</th>
                  <th>Joined</th>
                </tr>
              </thead>
              <tbody>
                {downline.map((m) => (
                  <tr key={m.user_id}>
                    <td>{m.full_name || '—'}</td>
                    <td>@{m.username}</td>
                    <td>{m.role_name}</td>
                    <td>{new Date(m.joined_at).toLocaleString()}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  )
}
