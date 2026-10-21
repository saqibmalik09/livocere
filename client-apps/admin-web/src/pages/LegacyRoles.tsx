import { useCallback, useEffect, useState, type CSSProperties } from 'react'
import { Link } from 'react-router-dom'
import { get, post, put } from '../lib/api'
import { when, type Page } from '../lib/roles'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { Select } from '../ui/Org'

type RoleOption = { id: number; slug: string; title: string }
type MapRow = { legacy_role: string; role_id?: number; enabled: boolean; role_title?: string; claims: number }
type RoleSummary = { legacy_role: string; total: number; by_state: Record<string, number> }
type Summary = {
  enabled: boolean
  total: number
  matched: number
  by_state: Record<string, number>
  by_role: RoleSummary[]
  map: MapRow[]
  roles: RoleOption[]
  states: { id: number; slug: string }[]
}
type Claim = {
  id: string
  legacy_user_id: number
  legacy_role: string
  legacy_status: string
  email: string
  full_name: string
  agency_name?: string
  legacy_parent_user_id?: number
  parent_email?: string
  user_id?: string
  username?: string
  request_id?: string
  membership_id?: string
  state: number
  state_slug: string
  note: string
  attempts: number
  updated_at: string
}
type SweepResult = { matched: number; requested: number; activated: number; skipped: number; waiting: number; errors: number }

const STATE_LABEL: Record<string, string> = {
  waiting_user: 'Not registered yet',
  waiting_map: 'Role not mapped',
  waiting_upline: 'Waiting for upline',
  requested: 'Request pending',
  active: 'Role active',
  skipped: 'Skipped',
}
const STATE_ORDER = ['requested', 'active', 'waiting_upline', 'waiting_user', 'waiting_map', 'skipped']

const selectStyle: CSSProperties = {
  height: 32,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 8px',
  background: 'var(--surface)',
  fontSize: 13,
  minWidth: 160,
}

/**
 * Legacy role import console (temporary). Role holders of the previous app
 * were loaded as "claims" keyed by email; once the switch is on, the server
 * matches them to accounts and opens ordinary pending role requests to the
 * same upline, without face verification. Which old role becomes which live
 * role is set here, so nothing about the catalogue is hardcoded.
 */
export function LegacyRolesPage() {
  const [summary, setSummary] = useState<Summary | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const load = useCallback(async () => {
    const r = await get<Summary>('/v1/admin/legacy-roles')
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setSummary(r.data)
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const apply = async (label: string, run: () => Promise<{ ok: boolean; message?: string; data?: Summary | SweepResult }>) => {
    setBusy(label)
    setError('')
    setOk('')
    const r = await run()
    setBusy('')
    if (!r.ok) {
      setError(r.message || 'Something went wrong.')
      return false
    }
    return r
  }

  const toggleEnabled = async (on: boolean) => {
    const r = await apply('enabled', () => put<Summary>('/v1/admin/legacy-roles/enabled', { enabled: on }))
    if (r && r.data) {
      setSummary(r.data as Summary)
      setOk(on ? 'Import is on. Matching accounts get a pending role request on the next pass.' : 'Import is off. Nothing more will be placed.')
    }
  }

  const setMap = async (legacyRole: string, roleId: number, enabled: boolean) => {
    const r = await apply(`map:${legacyRole}`, () => put<Summary>('/v1/admin/legacy-roles/map', { legacy_role: legacyRole, role_id: roleId, enabled }))
    if (r && r.data) setSummary(r.data as Summary)
  }

  const runNow = async () => {
    const r = await apply('run', () => post<SweepResult>('/v1/admin/legacy-roles/run'))
    if (r && r.data) {
      const s = r.data as SweepResult
      setOk(`Pass done: ${s.matched} matched, ${s.requested} requests opened, ${s.activated} already active, ${s.waiting} waiting, ${s.skipped} skipped${s.errors ? `, ${s.errors} errors` : ''}.`)
      void load()
    }
  }

  if (loading || !summary) {
    return (
      <div className="withdraw-page">
        {error ? <div className="err-banner">{error}</div> : <PageLoader label="Loading legacy import…" />}
      </div>
    )
  }

  const byState = summary.by_state || {}

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Legacy roles</h1>
          <p>
            Role holders from the previous app, matched by email. Each one becomes an ordinary pending request to the same upline,
            approved in Approvals as usual. No face verification on this path. Turn it off once the backup is consumed.
          </p>
        </div>
        <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
          <Button variant="secondary" loading={busy === 'run'} disabled={!summary.enabled} onClick={() => void runNow()}>
            Run now
          </Button>
          <Button loading={busy === 'enabled'} onClick={() => void toggleEnabled(!summary.enabled)}>
            {summary.enabled ? 'Turn off' : 'Turn on'}
          </Button>
        </div>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <div className="stats-grid" style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))', gap: 12 }}>
        <Stat label="Imported" value={summary.total} />
        <Stat label="Registered here" value={summary.matched} />
        {STATE_ORDER.map((s) => (
          <Stat key={s} label={STATE_LABEL[s] || s} value={byState[s] || 0} />
        ))}
      </div>

      <Card>
        <h2 style={{ marginTop: 0 }}>Old role → live role</h2>
        <p className="muted" style={{ marginTop: -6 }}>
          Pick the live role each old role becomes and switch it on. Rows left off are held as “Role not mapped” until you are ready
          (agencies first, hosts later).
        </p>
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Old role</th>
                <th>Claims</th>
                <th>Live role</th>
                <th>Placing</th>
                <th>Progress</th>
              </tr>
            </thead>
            <tbody>
              {summary.map.map((m) => {
                const rs = summary.by_role.find((r) => r.legacy_role === m.legacy_role)
                return (
                  <tr key={m.legacy_role}>
                    <td>
                      <code>{m.legacy_role}</code>
                    </td>
                    <td>{m.claims.toLocaleString()}</td>
                    <td>
                      <select
                        style={selectStyle}
                        value={m.role_id || 0}
                        disabled={busy === `map:${m.legacy_role}`}
                        onChange={(e) => void setMap(m.legacy_role, Number(e.target.value), m.enabled && Number(e.target.value) > 0)}
                      >
                        <option value={0}>— not mapped —</option>
                        {summary.roles.map((r) => (
                          <option key={r.id} value={r.id}>
                            {r.title} ({r.slug})
                          </option>
                        ))}
                      </select>
                    </td>
                    <td>
                      <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, cursor: m.role_id ? 'pointer' : 'not-allowed' }}>
                        <input
                          type="checkbox"
                          checked={m.enabled}
                          disabled={!m.role_id || busy === `map:${m.legacy_role}`}
                          onChange={(e) => void setMap(m.legacy_role, m.role_id || 0, e.target.checked)}
                        />
                        {m.enabled ? 'On' : 'Off'}
                      </label>
                    </td>
                    <td className="muted" style={{ fontSize: 12 }}>
                      {rs ? progressLine(rs.by_state) : '—'}
                    </td>
                  </tr>
                )
              })}
              {summary.map.length === 0 ? (
                <tr>
                  <td colSpan={5} className="muted">
                    No claims loaded yet. Run <code>tools/legacy_roles/load_dump.py</code> and apply its SQL on the server.
                  </td>
                </tr>
              ) : null}
            </tbody>
          </table>
        </div>
      </Card>

      <ClaimsTable summary={summary} />
    </div>
  )
}

function progressLine(by: Record<string, number>) {
  return STATE_ORDER.filter((s) => by[s])
    .map((s) => `${STATE_LABEL[s] || s}: ${by[s]}`)
    .join(' · ')
}

function Stat({ label, value }: { label: string; value: number }) {
  return (
    <Card>
      <div className="muted" style={{ fontSize: 12 }}>
        {label}
      </div>
      <div style={{ fontSize: 22, fontWeight: 700 }}>{value.toLocaleString()}</div>
    </Card>
  )
}

function ClaimsTable({ summary }: { summary: Summary }) {
  const [state, setState] = useState(0)
  const [role, setRole] = useState('')
  const [q, setQ] = useState('')
  const [items, setItems] = useState<Claim[]>([])
  const [next, setNext] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [retrying, setRetrying] = useState('')

  const load = useCallback(
    async (cursor: string, append: boolean) => {
      setLoading(true)
      const p = new URLSearchParams()
      if (state) p.set('state', String(state))
      if (role) p.set('legacy_role', role)
      if (q.trim()) p.set('q', q.trim())
      if (cursor) p.set('before', cursor)
      p.set('limit', '50')
      const r = await get<Page<Claim>>(`/v1/admin/legacy-roles/claims?${p.toString()}`)
      setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setError('')
      setItems((prev) => (append ? [...prev, ...(r.data.items || [])] : r.data.items || []))
      setNext(r.data.next_cursor || '')
    },
    [state, role, q],
  )

  useEffect(() => {
    const t = setTimeout(() => void load('', false), 250)
    return () => clearTimeout(t)
  }, [load])

  const retry = async (id: string) => {
    setRetrying(id)
    const r = await post<{ retried: boolean }>(`/v1/admin/legacy-roles/claims/${id}/retry`)
    setRetrying('')
    if (!r.ok) {
      setError(r.message)
      return
    }
    void load('', false)
  }

  return (
    <Card>
      <h2 style={{ marginTop: 0 }}>Claims</h2>
      <div className="org-toolbar">
        <Select label="State" value={state} onChange={(e) => setState(Number(e.target.value))}>
          <option value={0}>Any</option>
          {summary.states.map((s) => (
            <option key={s.id} value={s.id}>
              {STATE_LABEL[s.slug] || s.slug}
            </option>
          ))}
        </Select>
        <Select label="Old role" value={role} onChange={(e) => setRole(e.target.value)}>
          <option value="">Any</option>
          {summary.map.map((m) => (
            <option key={m.legacy_role} value={m.legacy_role}>
              {m.legacy_role}
            </option>
          ))}
        </Select>
        <Field label="Search" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Email, name or agency" />
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {loading && items.length === 0 ? (
        <PageLoader label="Loading claims…" />
      ) : items.length === 0 ? (
        <p className="muted" style={{ marginTop: 16 }}>
          Nothing matches those filters.
        </p>
      ) : (
        <div className="table-wrap" style={{ marginTop: 16 }}>
          <table className="table">
            <thead>
              <tr>
                <th>Person</th>
                <th>Old role</th>
                <th>Old upline</th>
                <th>Account here</th>
                <th>State</th>
                <th>Note</th>
                <th>Updated</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {items.map((c) => (
                <tr key={c.id}>
                  <td>
                    <div>{c.full_name || <span className="muted">—</span>}</div>
                    <div className="muted" style={{ fontSize: 12 }}>
                      {c.email}
                    </div>
                    {c.agency_name ? (
                      <div className="muted" style={{ fontSize: 12 }}>
                        {c.agency_name}
                      </div>
                    ) : null}
                  </td>
                  <td>
                    <code>{c.legacy_role}</code>
                    <div className="muted" style={{ fontSize: 12 }}>
                      {c.legacy_status}
                    </div>
                  </td>
                  <td className="muted" style={{ fontSize: 12 }}>
                    {c.parent_email || (c.legacy_parent_user_id ? `#${c.legacy_parent_user_id}` : 'top')}
                  </td>
                  <td>
                    {c.user_id ? (
                      <Link to={`/users/${c.user_id}`}>{c.username ? `@${c.username}` : c.user_id}</Link>
                    ) : (
                      <span className="muted">—</span>
                    )}
                    {c.request_id ? (
                      <div style={{ fontSize: 12 }}>
                        <Link to={`/approvals/${c.request_id}`}>Request {c.request_id}</Link>
                      </div>
                    ) : null}
                    {c.membership_id ? (
                      <div style={{ fontSize: 12 }}>
                        <Link to={`/members/${c.membership_id}`}>Membership {c.membership_id}</Link>
                      </div>
                    ) : null}
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>{STATE_LABEL[c.state_slug] || c.state_slug}</td>
                  <td className="muted" style={{ fontSize: 12, maxWidth: 320 }}>
                    {c.note || '—'}
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>{when(c.updated_at)}</td>
                  <td>
                    {c.state_slug !== 'active' && c.state_slug !== 'requested' ? (
                      <Button variant="secondary" loading={retrying === c.id} onClick={() => void retry(c.id)}>
                        Retry
                      </Button>
                    ) : null}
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
  )
}
