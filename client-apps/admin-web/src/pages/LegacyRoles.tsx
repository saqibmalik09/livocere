import { useCallback, useEffect, useState, type CSSProperties } from 'react'
import { Link } from 'react-router-dom'
import { get, post, put } from '../lib/api'
import { when, type Page } from '../lib/roles'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { Select } from '../ui/Org'

type RoleOption = { id: number; slug: string; title: string }
type MapRow = { legacy_role: string; role_id?: number; enabled: boolean; auto_approve: boolean; role_title?: string; claims: number }
type RoleSummary = { legacy_role: string; total: number; by_state: Record<string, number> }
type BalanceRoleTotal = { legacy_role: string; total: number; ready: number; credited: number; coins: number; beans: number }
type BalanceSummary = {
  enabled: boolean
  total: number
  by_state: Record<string, number>
  coins: number
  beans: number
  credited_coins: number
  credited_beans: number
  by_role: BalanceRoleTotal[]
  states: { id: number; slug: string }[]
}
type Summary = {
  enabled: boolean
  total: number
  matched: number
  by_state: Record<string, number>
  by_role: RoleSummary[]
  map: MapRow[]
  roles: RoleOption[]
  states: { id: number; slug: string }[]
  balances: BalanceSummary
}
type Upline = { membership_id: string; user_id: string; username?: string; email?: string; role_title: string }
type Plan = {
  action: 'place' | 'request' | 'active' | 'wait' | 'skip'
  reason?: string
  approve_now: boolean
  role_title?: string
  upline?: Upline
  top?: boolean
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
  parent_name?: string
  parent_role?: string
  parent_user_id?: string
  legacy_downline: number
  legacy_coins: number
  legacy_beans: number
  balance_state?: string
  user_id?: string
  username?: string
  user_email?: string
  request_id?: string
  membership_id?: string
  placed_under?: Upline
  plan?: Plan
  state: number
  state_slug: string
  excluded: boolean
  note: string
  attempts: number
  updated_at: string
}
type Balance = {
  legacy_user_id: number
  email: string
  full_name: string
  legacy_role?: string
  coins: number
  beans: number
  user_id?: string
  username?: string
  user_email?: string
  now_coins: number
  now_diamonds: number
  state: number
  state_slug: string
  excluded: boolean
  note: string
  credited_at?: string
  updated_at: string
}
type SweepResult = { matched: number; requested: number; activated: number; skipped: number; waiting: number; errors: number }
type RevertResult = { cancelled: number; revoked: number; left: number; errors: number }
type BalanceResult = { matched: number; credited: number; reverted: number; skipped: number; errors: number }

const STATE_LABEL: Record<string, string> = {
  waiting_user: 'Not registered yet',
  waiting_map: 'Role not mapped / off',
  waiting_upline: 'Waiting for upline',
  requested: 'Request pending',
  active: 'Role active',
  skipped: 'Skipped',
  reverted: 'Reverted',
}
const STATE_ORDER = ['requested', 'active', 'waiting_upline', 'waiting_user', 'waiting_map', 'skipped', 'reverted']
const BAL_LABEL: Record<string, string> = {
  waiting_user: 'Not registered yet',
  ready: 'Ready to credit',
  credited: 'Credited',
  reverted: 'Reverted',
  skipped: 'Skipped',
}
const BAL_ORDER = ['ready', 'credited', 'waiting_user', 'skipped', 'reverted']
const ACTION_LABEL: Record<Plan['action'], string> = {
  place: 'Will be placed (approve now)',
  request: 'Will send request to upline',
  active: 'Already holds the role',
  wait: 'Will wait',
  skip: 'Will skip',
}

const selectStyle: CSSProperties = {
  height: 32,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 8px',
  background: 'var(--surface)',
  fontSize: 13,
  minWidth: 150,
}
const small: CSSProperties = { fontSize: 12 }

function fmt(n: number) {
  return (n || 0).toLocaleString()
}

/**
 * Legacy import console (temporary). Role holders and wallets of the
 * previous app were loaded as rows keyed by email. Nothing is written until
 * an operator maps an old role to a live role, chooses how to place it (ask
 * the old upline, or approve now) and runs it; every row shows beforehand
 * where it would go and why, can be skipped, and a run can be reverted.
 */
export function LegacyRolesPage() {
  const [summary, setSummary] = useState<Summary | null>(null)
  const [tab, setTab] = useState<'roles' | 'balances'>('roles')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [refresh, setRefresh] = useState(0)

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

  const run = async <T,>(label: string, call: () => Promise<{ ok: boolean; message?: string; data?: T }>, done: (d: T) => void) => {
    setBusy(label)
    setError('')
    setOk('')
    const r = await call()
    setBusy('')
    if (!r.ok || r.data === undefined) {
      setError(r.message || 'Something went wrong.')
      return
    }
    done(r.data)
    setRefresh((n) => n + 1)
  }

  const setEnabled = (on: boolean) =>
    run('enabled', () => put<Summary>('/v1/admin/legacy-roles/enabled', { enabled: on }), (d) => {
      setSummary(d)
      setOk(on ? 'Roles import is on. Nothing moves until you press Run for a role.' : 'Roles import is off. Run is disabled.')
    })

  const setMap = (m: MapRow, patch: Partial<MapRow>) => {
    const next = { ...m, ...patch }
    return run(
      `map:${m.legacy_role}`,
      () =>
        put<Summary>('/v1/admin/legacy-roles/map', {
          legacy_role: m.legacy_role,
          role_id: next.role_id || 0,
          enabled: Boolean(next.role_id) && next.enabled,
          auto_approve: next.auto_approve,
        }),
      setSummary,
    )
  }

  const runRoles = (legacyRole?: string) =>
    run('run' + (legacyRole || ''), () => post<SweepResult>('/v1/admin/legacy-roles/run', legacyRole ? { legacy_role: legacyRole } : {}), (s) => {
      setOk(
        `Pass done${legacyRole ? ` for ${legacyRole}` : ''}: ${s.matched} newly matched, ${s.requested} requests sent, ${s.activated} placed/active, ${s.waiting} waiting, ${s.skipped} skipped${s.errors ? `, ${s.errors} errors` : ''}.`,
      )
      void load()
    })

  const revertRoles = (legacyRole: string) =>
    run('revert' + legacyRole, () => post<RevertResult>('/v1/admin/legacy-roles/revert', legacyRole ? { legacy_role: legacyRole } : {}), (s) => {
      setOk(`Reverted: ${s.cancelled} pending requests cancelled, ${s.revoked} memberships removed, ${s.left} left (not created by the import)${s.errors ? `, ${s.errors} errors` : ''}.`)
      void load()
    })

  const setBalancesEnabled = (on: boolean) =>
    run('bal-enabled', () => put<Summary>('/v1/admin/legacy-roles/balances/enabled', { enabled: on }), (d) => {
      setSummary(d)
      setOk(on ? 'Balances import is on. Ready rows are credited on the next pass.' : 'Balances import is off.')
    })

  const runBalances = (legacyRole: string) =>
    run('bal-run', () => post<BalanceResult>('/v1/admin/legacy-roles/balances/run', legacyRole && legacyRole !== '-' ? { legacy_role: legacyRole } : {}), (s) => {
      setOk(`Balances pass: ${s.matched} newly matched, ${s.credited} credited, ${s.skipped} skipped${s.errors ? `, ${s.errors} errors` : ''}.`)
      void load()
    })

  const revertBalances = (legacyRole: string) => {
    if (!window.confirm(`Take back every balance the import credited${legacyRole && legacyRole !== '-' ? ` for "${legacyRole}"` : ''}? People who already spent part of it keep what they have.`)) return
    return run('bal-revert', () => post<BalanceResult>('/v1/admin/legacy-roles/balances/revert', legacyRole && legacyRole !== '-' ? { legacy_role: legacyRole } : {}), (s) => {
      setOk(`Balances reverted: ${s.reverted}${s.errors ? `, ${s.errors} could not be (already spent or error)` : ''}.`)
      void load()
    })
  }

  if (loading || !summary) {
    return (
      <div className="withdraw-page">
        {error ? <div className="err-banner">{error}</div> : <PageLoader label="Loading legacy import…" />}
      </div>
    )
  }

  const byState = summary.by_state || {}
  const bal = summary.balances

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Legacy import</h1>
          <p>
            People from the previous app, matched by email only. Check each row's “Will go under” before you run; skip what should not
            move; revert what did. Hosts and agencies sit under the same upline they had, when that upline is here and holds a role
            they may report to — never under anyone else.
          </p>
        </div>
      </div>

      <div className="org-toolbar" style={{ gap: 8 }}>
        <Button variant={tab === 'roles' ? 'primary' : 'secondary'} onClick={() => setTab('roles')}>
          Roles · {fmt(summary.total)}
        </Button>
        <Button variant={tab === 'balances' ? 'primary' : 'secondary'} onClick={() => setTab('balances')}>
          Balances · {fmt(bal.total)}
        </Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      {tab === 'roles' ? (
        <>
          <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
            <Button loading={busy === 'enabled'} onClick={() => void setEnabled(!summary.enabled)}>
              {summary.enabled ? 'Turn roles import off' : 'Turn roles import on'}
            </Button>
            <Button variant="secondary" loading={busy === 'run'} disabled={!summary.enabled} onClick={() => void runRoles()}>
              Run all enabled roles
            </Button>
            <span className="muted" style={small}>
              Nothing is placed on its own. The background only matches emails of people who register; roles move only when you press Run.
            </span>
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))', gap: 12 }}>
            <Stat label="Imported" value={summary.total} />
            <Stat label="Registered here" value={summary.matched} />
            {STATE_ORDER.map((s) => (
              <Stat key={s} label={STATE_LABEL[s] || s} value={byState[s] || 0} />
            ))}
          </div>

          <Card>
            <h2 style={{ marginTop: 0 }}>Old role → live role</h2>
            <p className="muted" style={{ marginTop: -6 }}>
              Map each old role, choose how to place it, then run that role on its own. “Send for approval” opens a pending request the old
              upline approves in Approvals. “Approve now” places the member immediately with you as approver. Rows with placing off are
              only previewed.
            </p>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Old role</th>
                    <th>Users</th>
                    <th>Live role</th>
                    <th>Mode</th>
                    <th>Placing</th>
                    <th>Progress</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {summary.map.map((m) => {
                    const rs = summary.by_role.find((r) => r.legacy_role === m.legacy_role)
                    const b = busy === `map:${m.legacy_role}`
                    return (
                      <tr key={m.legacy_role}>
                        <td>
                          <code>{m.legacy_role}</code>
                        </td>
                        <td>{fmt(m.claims)}</td>
                        <td>
                          <select style={selectStyle} value={m.role_id || 0} disabled={b} onChange={(e) => void setMap(m, { role_id: Number(e.target.value) })}>
                            <option value={0}>— not mapped —</option>
                            {summary.roles.map((r) => (
                              <option key={r.id} value={r.id}>
                                {r.title} ({r.slug})
                              </option>
                            ))}
                          </select>
                        </td>
                        <td>
                          <select
                            style={selectStyle}
                            value={m.auto_approve ? 'now' : 'approval'}
                            disabled={b || !m.role_id}
                            onChange={(e) => void setMap(m, { auto_approve: e.target.value === 'now' })}
                          >
                            <option value="approval">Send for approval</option>
                            <option value="now">Approve now</option>
                          </select>
                        </td>
                        <td>
                          <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, cursor: m.role_id ? 'pointer' : 'not-allowed' }}>
                            <input type="checkbox" checked={m.enabled} disabled={!m.role_id || b} onChange={(e) => void setMap(m, { enabled: e.target.checked })} />
                            {m.enabled ? 'On' : 'Off'}
                          </label>
                        </td>
                        <td className="muted" style={small}>
                          {rs ? progressLine(rs.by_state, STATE_LABEL, STATE_ORDER) : '—'}
                        </td>
                        <td style={{ whiteSpace: 'nowrap' }}>
                          <Button
                            variant="secondary"
                            loading={busy === `run${m.legacy_role}`}
                            disabled={!summary.enabled || !m.enabled}
                            onClick={() => void runRoles(m.legacy_role)}
                          >
                            Run
                          </Button>
                        </td>
                      </tr>
                    )
                  })}
                  {summary.map.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="muted">
                        No claims loaded yet. Run <code>tools/legacy_roles/load_dump.py</code> and apply its SQL on the server.
                      </td>
                    </tr>
                  ) : null}
                </tbody>
              </table>
            </div>
          </Card>

          <RevertCard summary={summary} busy={busy} refresh={refresh} onConfirm={(r) => void revertRoles(r)} />

          <ClaimsTable summary={summary} refresh={refresh} onChanged={() => void load()} />
        </>
      ) : (
        <>
          <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
            <Button loading={busy === 'bal-enabled'} onClick={() => void setBalancesEnabled(!bal.enabled)}>
              {bal.enabled ? 'Turn balances import off' : 'Turn balances import on'}
            </Button>
            <span className="muted" style={small}>
              Old coins → coins, old beans → diamonds. Pick an old role below, check “Old balance” against “Balance now”, skip anyone who should
              not get it, then credit that role. One ledger entry per person, never twice.
            </span>
          </div>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))', gap: 12 }}>
            <Stat label="Old wallets" value={bal.total} />
            {BAL_ORDER.map((s) => (
              <Stat key={s} label={BAL_LABEL[s] || s} value={bal.by_state[s] || 0} />
            ))}
            <Stat label="Coins to credit" value={bal.coins} />
            <Stat label="Diamonds to credit" value={bal.beans} />
            <Stat label="Coins credited" value={bal.credited_coins} />
            <Stat label="Diamonds credited" value={bal.credited_beans} />
          </div>
          <BalancesTable
            summary={summary}
            refresh={refresh}
            busy={busy}
            onChanged={() => void load()}
            onCredit={(r) => void runBalances(r)}
            onRevert={(r) => void revertBalances(r)}
          />
        </>
      )}
    </div>
  )
}

function progressLine(by: Record<string, number>, labels: Record<string, string>, order: string[]) {
  return order
    .filter((s) => by[s])
    .map((s) => `${labels[s] || s}: ${by[s]}`)
    .join(' · ')
}

function Stat({ label, value }: { label: string; value: number }) {
  return (
    <Card>
      <div className="muted" style={small}>
        {label}
      </div>
      <div style={{ fontSize: 22, fontWeight: 700 }}>{fmt(value)}</div>
    </Card>
  )
}

function Person({ name, email, sub }: { name?: string; email?: string; sub?: string }) {
  return (
    <>
      <div>{name || <span className="muted">—</span>}</div>
      {email ? (
        <div className="muted" style={small}>
          {email}
        </div>
      ) : null}
      {sub ? (
        <div className="muted" style={small}>
          {sub}
        </div>
      ) : null}
    </>
  )
}

function UplineCell({ u, top }: { u?: Upline; top?: boolean }) {
  if (top) return <span>Top of tree</span>
  if (!u) return <span className="muted">—</span>
  return (
    <>
      <div>
        <Link to={`/members/${u.membership_id}`}>{u.username ? `@${u.username}` : u.email || u.membership_id}</Link>
      </div>
      <div className="muted" style={small}>
        {u.role_title}
        {u.email && u.username ? ` · ${u.email}` : ''}
      </div>
    </>
  )
}

/**
 * Revert what the import did, one old role at a time: pick the role, preview
 * every request/membership the import created for it, then confirm. Pending
 * requests are cancelled; approved memberships are removed and their
 * downline moves up to the upline they were placed under. People who held the
 * role before the import are never touched.
 */
function RevertCard({ summary, busy, refresh, onConfirm }: { summary: Summary; busy: string; refresh: number; onConfirm: (legacyRole: string) => void }) {
  const [role, setRole] = useState('')
  const [loaded, setLoaded] = useState<{ key: string; items: Claim[] } | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [confirmedKey, setConfirmedKey] = useState('')

  // A preview belongs to one role and one point in time; any run or revert
  // (refresh) or a role change makes it stale, so it disappears until re-previewed.
  const key = `${role}|${refresh}`
  const items = loaded && loaded.key === key ? loaded.items : null
  const confirmed = confirmedKey === key
  const setConfirmed = (on: boolean) => setConfirmedKey(on ? key : '')

  const preview = async () => {
    setLoading(true)
    setError('')
    setConfirmedKey('')
    const r = await get<Page<Claim>>(`/v1/admin/legacy-roles/revert?legacy_role=${encodeURIComponent(role)}`)
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setLoaded({ key, items: r.data.items || [] })
  }

  const pending = items?.filter((c) => c.state_slug === 'requested').length || 0
  const active = items?.filter((c) => c.state_slug === 'active').length || 0
  const reverting = busy === 'revert' + role

  return (
    <Card>
      <h2 style={{ marginTop: 0 }}>Revert an import</h2>
      <p className="muted" style={{ marginTop: -6 }}>
        Choose an old role and preview everything the import did for it. Confirm to cancel its pending requests and remove the memberships it
        created (their downline moves up to the upline they were placed under). Roles people held before the import stay.
      </p>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <select style={selectStyle} value={role} onChange={(e) => setRole(e.target.value)}>
          <option value="">All old roles</option>
          {summary.map.map((m) => (
            <option key={m.legacy_role} value={m.legacy_role}>
              {m.legacy_role}
            </option>
          ))}
        </select>
        <Button variant="secondary" loading={loading} onClick={() => void preview()}>
          Preview revert
        </Button>
        {items ? (
          <>
            <span style={small}>
              <b>{fmt(items.length)}</b> to revert · {fmt(pending)} pending requests · {fmt(active)} active memberships
            </span>
            {items.length > 0 ? (
              confirmed ? (
                <Button variant="danger" loading={reverting} onClick={() => onConfirm(role)}>
                  Yes, revert {fmt(items.length)} now
                </Button>
              ) : (
                <Button variant="danger" onClick={() => setConfirmed(true)}>
                  Revert {fmt(items.length)}…
                </Button>
              )
            ) : null}
            {confirmed && !reverting ? (
              <Button variant="ghost" onClick={() => setConfirmed(false)}>
                Cancel
              </Button>
            ) : null}
          </>
        ) : null}
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {items && items.length > 0 ? (
        <div className="table-wrap" style={{ marginTop: 12, maxHeight: 420, overflow: 'auto' }}>
          <table className="table">
            <thead>
              <tr>
                <th>Previous app</th>
                <th>Old role</th>
                <th>Account here</th>
                <th>Placed under</th>
                <th>What the import did</th>
                <th>Will become</th>
              </tr>
            </thead>
            <tbody>
              {items.map((c) => (
                <tr key={c.id}>
                  <td>
                    <Person name={c.full_name} email={c.email} />
                  </td>
                  <td>
                    <code>{c.legacy_role}</code>
                  </td>
                  <td>
                    {c.user_id ? (
                      <Link to={`/users/${c.user_id}`}>{c.username ? `@${c.username}` : c.user_email || c.user_id}</Link>
                    ) : (
                      <span className="muted">—</span>
                    )}
                  </td>
                  <td>
                    <UplineCell u={c.placed_under} top={!c.placed_under && c.state_slug === 'active'} />
                  </td>
                  <td style={small}>
                    {c.state_slug === 'active' ? (
                      <>
                        Placed · {c.membership_id ? <Link to={`/members/${c.membership_id}`}>membership</Link> : null}
                      </>
                    ) : (
                      <>
                        Request sent · {c.request_id ? <Link to={`/approvals/${c.request_id}`}>request</Link> : null}
                      </>
                    )}
                  </td>
                  <td style={small}>{c.state_slug === 'active' ? 'Role removed; downline moves up' : 'Request cancelled'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : items ? (
        <p className="muted" style={{ marginBottom: 0 }}>
          Nothing to revert for this selection.
        </p>
      ) : null}
    </Card>
  )
}

function ClaimsTable({ summary, refresh, onChanged }: { summary: Summary; refresh: number; onChanged: () => void }) {
  const [state, setState] = useState(0)
  const [role, setRole] = useState('')
  const [action, setAction] = useState('')
  const [q, setQ] = useState('')
  const [items, setItems] = useState<Claim[]>([])
  const [next, setNext] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [acting, setActing] = useState('')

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
  }, [load, refresh])

  const act = async (id: string, what: 'retry' | 'skip' | 'run' | 'revert') => {
    setActing(`${what}:${id}`)
    const r =
      what === 'run'
        ? await post<SweepResult>('/v1/admin/legacy-roles/run', { ids: [id] })
        : what === 'revert'
          ? await post<RevertResult>('/v1/admin/legacy-roles/revert', { ids: [id] })
          : await post<{ ok: boolean }>(`/v1/admin/legacy-roles/claims/${id}/${what}`)
    setActing('')
    if (!r.ok) {
      setError(r.message)
      return
    }
    void load('', false)
    onChanged()
  }

  const visible = action ? items.filter((c) => (c.plan?.action || (c.state_slug === 'requested' || c.state_slug === 'active' ? c.state_slug : '')) === action) : items

  return (
    <Card>
      <h2 style={{ marginTop: 0 }}>People</h2>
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
        <Select label="Next run would" value={action} onChange={(e) => setAction(e.target.value)}>
          <option value="">Anything</option>
          <option value="place">Place (approve now)</option>
          <option value="request">Send request</option>
          <option value="wait">Wait</option>
          <option value="skip">Skip</option>
          <option value="active">Already active</option>
        </Select>
        <Field label="Search" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Email, name, agency or old id" />
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {loading && items.length === 0 ? (
        <PageLoader label="Loading people…" />
      ) : visible.length === 0 ? (
        <p className="muted" style={{ marginTop: 16 }}>
          Nothing matches those filters.
        </p>
      ) : (
        <div className="table-wrap" style={{ marginTop: 16 }}>
          <table className="table">
            <thead>
              <tr>
                <th>Previous app</th>
                <th>Old upline</th>
                <th>Old wallet</th>
                <th>Account here</th>
                <th>Will go under / placed under</th>
                <th>Next run</th>
                <th>State</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {visible.map((c) => {
                const placed = c.state_slug === 'requested' || c.state_slug === 'active'
                return (
                  <tr key={c.id}>
                    <td>
                      <Person name={c.full_name} email={c.email} sub={`${c.legacy_role} · ${c.legacy_status}${c.agency_name ? ` · ${c.agency_name}` : ''}${c.legacy_downline ? ` · ${c.legacy_downline} downline` : ''}`} />
                    </td>
                    <td>
                      {c.legacy_parent_user_id ? (
                        <Person name={c.parent_name} email={c.parent_email || `#${c.legacy_parent_user_id}`} sub={`${c.parent_role || 'unknown role'}${c.parent_user_id ? ' · registered' : ' · not registered'}`} />
                      ) : (
                        <span className="muted">none (top)</span>
                      )}
                    </td>
                    <td style={{ whiteSpace: 'nowrap' }}>
                      {c.legacy_coins || c.legacy_beans ? (
                        <>
                          <div>{fmt(c.legacy_coins)} coins</div>
                          <div>{fmt(c.legacy_beans)} beans → diamonds</div>
                          {c.balance_state ? (
                            <div className="muted" style={small}>
                              {BAL_LABEL[c.balance_state] || c.balance_state}
                            </div>
                          ) : null}
                        </>
                      ) : (
                        <span className="muted">—</span>
                      )}
                    </td>
                    <td>
                      {c.user_id ? (
                        <>
                          <div>
                            <Link to={`/users/${c.user_id}`}>{c.username ? `@${c.username}` : c.user_id}</Link>
                          </div>
                          {c.user_email && c.user_email.toLowerCase() !== c.email.toLowerCase() ? (
                            <div className="muted" style={small}>
                              {c.user_email}
                            </div>
                          ) : null}
                          {c.request_id ? (
                            <div style={small}>
                              <Link to={`/approvals/${c.request_id}`}>Request {c.request_id}</Link>
                            </div>
                          ) : null}
                          {c.membership_id ? (
                            <div style={small}>
                              <Link to={`/members/${c.membership_id}`}>Membership {c.membership_id}</Link>
                            </div>
                          ) : null}
                        </>
                      ) : (
                        <span className="muted">not registered</span>
                      )}
                    </td>
                    <td>
                      {placed ? (
                        <UplineCell u={c.placed_under} top={!c.placed_under && Boolean(c.membership_id || c.request_id)} />
                      ) : c.plan ? (
                        <UplineCell u={c.plan.upline} top={c.plan.top} />
                      ) : (
                        <span className="muted">—</span>
                      )}
                    </td>
                    <td style={{ maxWidth: 300 }}>
                      {placed ? (
                        <span className="muted" style={small}>
                          {c.state_slug === 'requested' ? 'Waiting for the upline to approve.' : 'Done.'}
                        </span>
                      ) : c.plan ? (
                        <>
                          <div>{ACTION_LABEL[c.plan.action]}</div>
                          {c.plan.reason ? (
                            <div className="muted" style={small}>
                              {c.plan.reason}
                            </div>
                          ) : null}
                        </>
                      ) : (
                        <span className="muted" style={small}>
                          {c.note || '—'}
                        </span>
                      )}
                    </td>
                    <td style={{ whiteSpace: 'nowrap' }}>
                      <div>{STATE_LABEL[c.state_slug] || c.state_slug}</div>
                      <div className="muted" style={small}>
                        {when(c.updated_at)}
                      </div>
                      {c.note && c.plan && c.note !== c.plan.reason ? (
                        <div className="muted" style={{ ...small, maxWidth: 220 }}>
                          {c.note}
                        </div>
                      ) : null}
                    </td>
                    <td style={{ whiteSpace: 'nowrap' }}>
                      {placed ? (
                        <Button variant="secondary" loading={acting === `revert:${c.id}`} onClick={() => void act(c.id, 'revert')}>
                          Revert
                        </Button>
                      ) : (
                        <>
                          {c.plan && (c.plan.action === 'place' || c.plan.action === 'request') && summary.enabled ? (
                            <Button variant="secondary" loading={acting === `run:${c.id}`} onClick={() => void act(c.id, 'run')}>
                              Run this one
                            </Button>
                          ) : null}{' '}
                          {c.excluded || c.state_slug === 'skipped' || c.state_slug === 'reverted' ? (
                            <Button variant="secondary" loading={acting === `retry:${c.id}`} onClick={() => void act(c.id, 'retry')}>
                              Retry
                            </Button>
                          ) : (
                            <Button variant="secondary" loading={acting === `skip:${c.id}`} onClick={() => void act(c.id, 'skip')}>
                              Skip
                            </Button>
                          )}
                        </>
                      )}
                    </td>
                  </tr>
                )
              })}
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

function BalancesTable({
  summary,
  refresh,
  busy,
  onChanged,
  onCredit,
  onRevert,
}: {
  summary: Summary
  refresh: number
  busy: string
  onChanged: () => void
  onCredit: (legacyRole: string) => void
  onRevert: (legacyRole: string) => void
}) {
  const [state, setState] = useState(0)
  const [role, setRole] = useState('')
  const [q, setQ] = useState('')
  const [items, setItems] = useState<Balance[]>([])
  const [next, setNext] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [acting, setActing] = useState('')

  const load = useCallback(
    async (cursor: string, append: boolean) => {
      setLoading(true)
      const p = new URLSearchParams()
      if (state) p.set('state', String(state))
      if (role) p.set('legacy_role', role)
      if (q.trim()) p.set('q', q.trim())
      if (cursor) p.set('before', cursor)
      p.set('limit', '50')
      const r = await get<Page<Balance>>(`/v1/admin/legacy-roles/balances?${p.toString()}`)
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
  }, [load, refresh])

  const roleTotals = summary.balances.by_role || []
  const scope = role ? roleTotals.find((r) => (r.legacy_role || '-') === role) : undefined
  const ready = scope ? scope.ready : summary.balances.by_state.ready || 0
  const credited = scope ? scope.credited : summary.balances.by_state.credited || 0
  const scopeLabel = role ? (role === '-' ? 'people without a role' : `"${role}"`) : 'every role'

  const act = async (id: number, what: 'retry' | 'skip' | 'credit' | 'revert') => {
    setActing(`${what}:${id}`)
    const r =
      what === 'credit'
        ? await post<BalanceResult>('/v1/admin/legacy-roles/balances/run', { ids: [String(id)] })
        : what === 'revert'
          ? await post<BalanceResult>('/v1/admin/legacy-roles/balances/revert', { ids: [String(id)] })
          : await post<{ ok: boolean }>(`/v1/admin/legacy-roles/balances/${id}/${what}`)
    setActing('')
    if (!r.ok) {
      setError(r.message)
      return
    }
    void load('', false)
    onChanged()
  }

  return (
    <Card>
      <h2 style={{ marginTop: 0 }}>Old wallets</h2>
      <div className="org-toolbar">
        <Select label="Old role" value={role} onChange={(e) => setRole(e.target.value)}>
          <option value="">Any</option>
          {roleTotals.map((r) => (
            <option key={r.legacy_role || '-'} value={r.legacy_role || '-'}>
              {r.legacy_role || 'No role'} · {fmt(r.total)} · {fmt(r.coins)} coins · {fmt(r.beans)} beans
            </option>
          ))}
        </Select>
        <Select label="State" value={state} onChange={(e) => setState(Number(e.target.value))}>
          <option value={0}>Any</option>
          {summary.balances.states.map((s) => (
            <option key={s.id} value={s.id}>
              {BAL_LABEL[s.slug] || s.slug}
            </option>
          ))}
        </Select>
        <Field label="Search" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Email, name or old id" />
      </div>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap', marginTop: 8 }}>
        <Button variant="secondary" loading={busy === 'bal-run'} disabled={!summary.balances.enabled || !ready} onClick={() => onCredit(role)}>
          Credit {fmt(ready)} ready for {scopeLabel}
        </Button>
        <Button variant="secondary" loading={busy === 'bal-revert'} disabled={!credited} onClick={() => onRevert(role)}>
          Revert {fmt(credited)} credited for {scopeLabel}
        </Button>
        {!summary.balances.enabled ? (
          <span className="muted" style={small}>
            Turn balances import on to credit.
          </span>
        ) : null}
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {loading && items.length === 0 ? (
        <PageLoader label="Loading wallets…" />
      ) : items.length === 0 ? (
        <p className="muted" style={{ marginTop: 16 }}>
          Nothing matches those filters.
        </p>
      ) : (
        <div className="table-wrap" style={{ marginTop: 16 }}>
          <table className="table">
            <thead>
              <tr>
                <th>Previous app</th>
                <th>Old balance (coins / beans)</th>
                <th>Account here</th>
                <th>Balance now (coins / diamonds)</th>
                <th>After credit</th>
                <th>State</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {items.map((b) => (
                <tr key={b.legacy_user_id}>
                  <td>
                    <Person name={b.full_name} email={b.email} sub={b.legacy_role || undefined} />
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    <div>{fmt(b.coins)} coins</div>
                    <div>{fmt(b.beans)} beans</div>
                  </td>
                  <td>
                    {b.user_id ? (
                      <>
                        <div>
                          <Link to={`/users/${b.user_id}`}>{b.username ? `@${b.username}` : b.user_id}</Link>
                        </div>
                        {b.user_email && b.user_email.toLowerCase() !== b.email.toLowerCase() ? (
                          <div className="muted" style={small}>
                            {b.user_email}
                          </div>
                        ) : null}
                      </>
                    ) : (
                      <span className="muted">not registered</span>
                    )}
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    {b.user_id ? (
                      <>
                        <div>{fmt(b.now_coins)} coins</div>
                        <div>{fmt(b.now_diamonds)} diamonds</div>
                      </>
                    ) : (
                      <span className="muted">—</span>
                    )}
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    {b.user_id && b.state_slug === 'ready' ? (
                      <>
                        <div>{fmt(b.now_coins + b.coins)} coins</div>
                        <div>{fmt(b.now_diamonds + b.beans)} diamonds</div>
                      </>
                    ) : b.state_slug === 'credited' ? (
                      <>
                        <div>Added +{fmt(b.coins)} coins</div>
                        <div>Added +{fmt(b.beans)} diamonds</div>
                        <div className="muted" style={small}>
                          once · {when(b.credited_at || b.updated_at)}
                        </div>
                      </>
                    ) : (
                      <span className="muted">—</span>
                    )}
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    <div>{BAL_LABEL[b.state_slug] || b.state_slug}</div>
                    <div className="muted" style={small}>
                      {when(b.credited_at || b.updated_at)}
                    </div>
                    {b.note ? (
                      <div className="muted" style={{ ...small, maxWidth: 220 }}>
                        {b.note}
                      </div>
                    ) : null}
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    {b.state_slug === 'credited' ? (
                      <Button variant="secondary" loading={acting === `revert:${b.legacy_user_id}`} onClick={() => void act(b.legacy_user_id, 'revert')}>
                        Revert
                      </Button>
                    ) : b.state_slug === 'reverted' ? null : (
                      <>
                        {b.state_slug === 'ready' && summary.balances.enabled ? (
                          <Button variant="secondary" loading={acting === `credit:${b.legacy_user_id}`} onClick={() => void act(b.legacy_user_id, 'credit')}>
                            Credit
                          </Button>
                        ) : null}{' '}
                        {b.excluded || b.state_slug === 'skipped' ? (
                          <Button variant="secondary" loading={acting === `retry:${b.legacy_user_id}`} onClick={() => void act(b.legacy_user_id, 'retry')}>
                            Retry
                          </Button>
                        ) : (
                          <Button variant="secondary" loading={acting === `skip:${b.legacy_user_id}`} onClick={() => void act(b.legacy_user_id, 'skip')}>
                            Skip
                          </Button>
                        )}
                      </>
                    )}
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
