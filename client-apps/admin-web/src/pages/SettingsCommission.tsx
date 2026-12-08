import { Fragment, useCallback, useEffect, useMemo, useState, type CSSProperties } from 'react'
import { del, get, post, put } from '../lib/api'
import { rolesApi, type RoleView } from '../lib/roles'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

/**
 * Role commission programs: users holding the picked roles earn a
 * percentage of gift diamonds their downline (and optionally their own id)
 * receive. Each program has its own policy — Agency can use one team level
 * paid daily; OT manager can keep per-host bands paid at period close.
 * Hosts always keep 100% of their gifts; commission is platform-funded extra.
 * Edits here only shape periods that close later; finalized periods stay.
 */

type Tier = {
  id?: string
  min_diamonds: number
  max_diamonds: number
  rate_bps: number
  /** Active downline members this level needs. Read only when the program's target is on. */
  min_members?: number
}

type Program = {
  id: string
  label: string
  enabled: boolean
  role_ids: number[]
  counted_role_ids: number[]
  max_depth: number
  period_kind: 'day' | 'week' | 'month'
  claim_required: boolean
  auto_claim_day: number
  claim_expiry_days: number
  /** What the downline base counts: gift diamonds, paid chat & call earnings, or both. */
  source?: 'gifts' | 'paid_contact' | 'both'
  /** host = each member's own diamonds pick a rate; team = one rate for every host. */
  rate_basis?: 'host' | 'team'
  include_self?: boolean
  payout_kind?: 'period' | 'daily'
  level_lock?: boolean
  /** Opt-in active-team target. Off = levels grade on diamonds alone, as before. */
  target_enabled?: boolean
  /** Downline roles counted toward the target; empty = every role counts. */
  target_role_ids?: number[]
  /** Diamonds a member must receive in the period to count as active; 0 = not required. */
  target_min_diamonds?: number
  archived_at?: string
  tiers: Tier[]
}

const SOURCE_LABEL: Record<string, string> = {
  gifts: 'Gift diamonds',
  paid_contact: 'Paid chat & calls',
  both: 'Gifts + paid chat & calls',
}

type Period = {
  id: string
  program_id: string
  user_id: string
  period_key: string
  label: string
  base_diamonds: number
  commission_diamonds: number
  host_count: number
  status: string
  finalized_at: string
  expires_at?: string
  claimed_at?: string
}

type PeriodHost = {
  user_id: string
  username: string
  full_name: string
  diamonds: number
  rate_bps: number
  commission_diamonds: number
}

type Check = {
  code: string
  ok: boolean
  value: number
  need?: number
  at_least?: boolean
}

type LiveRow = {
  user_id: string
  username: string
  full_name: string
  matched_role_ids: number[]
  host_count: number
  base_diamonds: number
  estimate_diamonds: number
  current_level: number
  current_rate_bps: number
  current_min: number
  next_tier_min: number
  next_rate_bps: number
  remaining: number
  active_members?: number
  target_members?: number
  checks: Check[]
  reason?: string
}

type LivePage = {
  period_key: string
  counts_from: string
  settles_at: string
  rows: LiveRow[]
  next?: string
}

type LiveHost = {
  user_id: string
  username: string
  full_name: string
  diamonds: number
  level: number
  rate_bps: number
  commission_diamonds: number
  next_tier_min: number
  next_rate_bps: number
  remaining: number
}

type Draft = Omit<Program, 'id'> & { id?: string }

const emptyDraft = (): Draft => ({
  label: '',
  enabled: false,
  role_ids: [],
  counted_role_ids: [],
  max_depth: 1,
  period_kind: 'month',
  claim_required: false,
  auto_claim_day: 0,
  claim_expiry_days: 0,
  source: 'gifts',
  rate_basis: 'team',
  include_self: true,
  payout_kind: 'daily',
  level_lock: true,
  target_enabled: false,
  target_role_ids: [],
  target_min_diamonds: 0,
  tiers: [{ min_diamonds: 0, max_diamonds: 0, rate_bps: 1000, min_members: 0 }],
})

function policySummary(p: Program): string {
  const bits = [
    p.rate_basis === 'team' ? 'One team rate' : 'Per-host rate',
    p.payout_kind === 'daily' ? 'Daily credit' : 'Pay at period close',
  ]
  if (p.include_self) bits.push('Includes own ID')
  if (p.rate_basis === 'team' && p.level_lock) bits.push('Level locked for the period')
  if (p.target_enabled) bits.push('Needs an active team')
  return bits.join(' · ')
}

const selectStyle: CSSProperties = {
  height: 36,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 10px',
  background: 'var(--surface)',
  fontSize: 13,
}

const fmt = new Intl.NumberFormat('en-US')
const pct = (bps: number) => `${(bps / 100).toFixed(bps % 100 === 0 ? 0 : 2)}%`

export function SettingsCommissionPage() {
  const [programs, setPrograms] = useState<Program[]>([])
  const [roles, setRoles] = useState<RoleView[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [draft, setDraft] = useState<Draft | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    const [r, rr] = await Promise.all([
      get<{ programs: Program[] }>('/v1/admin/commission/programs'),
      rolesApi.list(),
    ])
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setPrograms(r.data.programs || [])
    if (rr.ok) setRoles((rr.data.items || []).filter((x) => x.status === 2))
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const archive = async (p: Program) => {
    if (!window.confirm(`Archive "${p.label}"? It stops running; finalized history stays.`)) return
    const r = await del(`/v1/admin/commission/programs/${p.id}`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(`"${p.label}" archived.`)
    void load()
  }

  if (loading) {
    return (
      <div className="withdraw-page">
        <PageLoader label="Loading commission programs…" />
      </div>
    )
  }

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Role commissions</h1>
          <p>
            Each program is its own policy: pick the roles that earn it, whether every host shares one team level
            (Agency) or each host has its own band (OT manager and others), whether sending to the earner&apos;s own
            ID counts, and whether commission credits daily or when the period closes. Hosts always keep 100% of
            their gifts — the commission is extra, funded by the platform. Edits apply to future periods only.
          </p>
        </div>
        <Button onClick={() => setDraft(emptyDraft())}>New program</Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      {draft ? (
        <ProgramEditor
          draft={draft}
          roles={roles}
          onClose={() => setDraft(null)}
          onSaved={(msg) => {
            setDraft(null)
            setOk(msg)
            setError('')
            void load()
          }}
          onError={setError}
        />
      ) : null}

      <Card>
        {programs.length === 0 ? (
          <p className="muted">No programs yet. Create one to start paying role commissions.</p>
        ) : (
          <table className="data-table" style={{ width: '100%' }}>
            <thead>
              <tr>
                <th>Program</th>
                <th>Roles</th>
                <th>Period</th>
                <th>Policy</th>
                <th>Levels</th>
                <th>Claim</th>
                <th>Status</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {programs.map((p) => (
                <tr key={p.id}>
                  <td style={{ fontWeight: 600 }}>{p.label}</td>
                  <td>{p.role_ids.map((id) => roles.find((r) => r.id === Number(id))?.title || `#${id}`).join(', ')}</td>
                  <td>
                    {p.period_kind}
                    <div className="muted" style={{ fontSize: 11 }}>
                      {SOURCE_LABEL[p.source || 'gifts']}
                    </div>
                  </td>
                  <td style={{ fontSize: 12 }}>{policySummary(p)}</td>
                  <td>
                    {p.tiers.map((t) => (
                      <div key={`${t.min_diamonds}-${t.max_diamonds}`} style={{ whiteSpace: 'nowrap', fontSize: 12 }}>
                        {fmt.format(t.min_diamonds)} – {t.max_diamonds === 0 ? '∞' : fmt.format(t.max_diamonds)} →{' '}
                        {pct(t.rate_bps)}
                        {p.target_enabled && (t.min_members || 0) > 0
                          ? ` · ${fmt.format(t.min_members || 0)} active`
                          : ''}
                      </div>
                    ))}
                  </td>
                  <td style={{ fontSize: 12 }}>
                    {p.claim_required ? (
                      <>
                        In-app claim
                        {p.auto_claim_day > 0 ? <div>auto on day {p.auto_claim_day}</div> : null}
                        {p.claim_expiry_days > 0 ? <div>expires after {p.claim_expiry_days}d</div> : <div>never expires</div>}
                      </>
                    ) : (
                      'Direct credit'
                    )}
                  </td>
                  <td>
                    <span className={`chip${p.enabled ? ' is-active' : ''}`}>{p.enabled ? 'Enabled' : 'Off'}</span>
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    <Button variant="ghost" onClick={() => setDraft({ ...p, tiers: p.tiers.map((t) => ({ ...t })) })}>
                      Edit
                    </Button>{' '}
                    <Button variant="ghost" onClick={() => void archive(p)}>
                      Archive
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>

      <LiveProgressCard programs={programs} roles={roles} />
      <PeriodsCard programs={programs} />
    </div>
  )
}

const roleTitle = (roles: RoleView[], id: number) => {
  const r = roles.find((x) => x.id === Number(id))
  return r?.title || r?.name || `#${id}`
}

const countText = (c: Check) => `${c.at_least ? '≥ ' : ''}${fmt.format(c.value)}`

/** One plain line per criterion, with the measured value. */
function checkLine(c: Check, row: LiveRow, program: Program, roles: RoleView[]): string {
  switch (c.code) {
    case 'program_running':
      return c.ok ? 'Program running' : 'Program off or not started yet'
    case 'role_matched':
      return c.ok
        ? `Role matched: ${row.matched_role_ids.map((id) => roleTitle(roles, id)).join(', ')}`
        : `Holds none of: ${program.role_ids.map((id) => roleTitle(roles, id)).join(', ')}`
    case 'org_membership':
      return c.ok
        ? 'Has a place in the organisation tree for that role'
        : 'Role is held without a place in the organisation tree, so nobody is under it'
    case 'downline_in_depth':
      return `Members under them within depth ${program.max_depth}: ${countText(c)}`
    case 'counted_roles':
      return program.counted_role_ids.length === 0
        ? `Counted members (all roles): ${countText(c)}`
        : `Counted members (${program.counted_role_ids.map((id) => roleTitle(roles, id)).join(', ')}): ${countText(c)}`
    case 'received_since_start':
      return `${SOURCE_LABEL[program.source || 'gifts']} received since start: ${fmt.format(c.value)}`
    case 'active_team': {
      const who =
        (program.target_role_ids || []).length === 0
          ? 'members'
          : (program.target_role_ids || []).map((id) => roleTitle(roles, id)).join(', ')
      const bar = (program.target_min_diamonds || 0) > 0
        ? ` (active = received ${fmt.format(program.target_min_diamonds || 0)}+ this period)`
        : ' (every live member counts)'
      return c.ok
        ? `Active ${who}: ${countText(c)}${bar}`
        : `Active ${who}: ${countText(c)} of ${fmt.format(c.need || 0)} needed for Level 1${bar}`
    }
    case 'level_reached':
      if (program.rate_basis === 'team') {
        return c.ok
          ? `Team is at a paying level`
          : `Team sending has not reached Level 1 (min ${fmt.format(c.need || 0)} diamonds for the whole team)`
      }
      return c.ok
        ? `Hosts at a paying level: ${fmt.format(c.value)}`
        : `No host has reached Level 1 (min ${fmt.format(c.need || 0)} diamonds per host)`
    default:
      return c.code
  }
}

function nextLevelText(level: number, rate: number, nextMin: number, nextRate: number, remaining: number) {
  const now = level > 0 ? `Level ${level} (${pct(rate)})` : 'Below Level 1'
  if (nextMin <= 0) return level > 0 ? `${now} · top level` : now
  return `${now} · ${fmt.format(remaining)} more to Level ${level + 1} (${pct(nextRate)})`
}

/** "7 / 10 active" — the member side of the next level, or '' when there is no target. */
function activeTeamText(row: LiveRow, program: Program): string {
  if (!program.target_enabled) return ''
  const target = row.target_members || 0
  const have = row.active_members || 0
  if (target <= 0) return `${fmt.format(have)} active`
  return `${fmt.format(have)} / ${fmt.format(target)} active`
}

function LiveProgressCard({ programs, roles }: { programs: Program[]; roles: RoleView[] }) {
  const running = useMemo(() => programs.filter((p) => !p.archived_at), [programs])
  const [programID, setProgramID] = useState('')
  const [onlyMissing, setOnlyMissing] = useState(false)
  const [page, setPage] = useState<LivePage | null>(null)
  const [rows, setRows] = useState<LiveRow[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState('')
  const [hosts, setHosts] = useState<Record<string, LiveHost[]>>({})

  const program = running.find((p) => p.id === programID)

  useEffect(() => {
    if (!programID && running.length > 0) setProgramID(running[0].id)
  }, [programID, running])

  const fetchPage = useCallback(
    async (after: string) => {
      if (!programID) return
      setLoading(true)
      const q = new URLSearchParams({ limit: '50' })
      if (after) q.set('after', after)
      if (onlyMissing) q.set('only_missing', '1')
      const r = await get<LivePage>(`/v1/admin/commission/programs/${programID}/live?${q.toString()}`)
      setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setError('')
      setPage(r.data)
      setRows((old) => (after ? [...old, ...(r.data.rows || [])] : r.data.rows || []))
    },
    [programID, onlyMissing],
  )

  useEffect(() => {
    setRows([])
    setHosts({})
    setOpen('')
    void fetchPage('')
  }, [fetchPage])

  const toggleHosts = async (userID: string) => {
    if (open === userID) {
      setOpen('')
      return
    }
    setOpen(userID)
    if (!hosts[userID]) {
      const r = await get<{ hosts: LiveHost[] }>(`/v1/admin/commission/programs/${programID}/live/${userID}/hosts`)
      if (r.ok) setHosts((old) => ({ ...old, [userID]: r.data.hosts || [] }))
    }
  }

  if (running.length === 0) return null

  return (
    <Card>
      <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
        <h2 style={{ margin: 0, flex: 1 }}>Live progress (this period)</h2>
        <select style={selectStyle} value={programID} onChange={(e) => setProgramID(e.target.value)}>
          {running.map((p) => (
            <option key={p.id} value={p.id}>
              {p.label}
            </option>
          ))}
        </select>
        <label style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 13, cursor: 'pointer' }}>
          <input type="checkbox" checked={onlyMissing} onChange={(e) => setOnlyMissing(e.target.checked)} />
          Only users with something missing
        </label>
      </div>
      {page ? (
        <p className="muted" style={{ fontSize: 12 }}>
          Period {page.period_key} · counting since {page.counts_from} · settles{' '}
          {new Date(page.settles_at).toLocaleString()}. Numbers are live estimates; they lock when the period settles.
        </p>
      ) : null}
      {error ? <div className="err-banner">{error}</div> : null}
      {loading && rows.length === 0 ? (
        <PageLoader label="Loading live progress…" />
      ) : rows.length === 0 ? (
        <p className="muted">{onlyMissing ? 'Nobody on this page is missing a criterion.' : 'No users hold the earning roles yet.'}</p>
      ) : (
        <table className="data-table" style={{ width: '100%' }}>
          <thead>
            <tr>
              <th>User</th>
              <th>Hosts</th>
              <th>Team diamonds</th>
              <th>Commission so far</th>
              <th>Team level</th>
              <th>Status</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => {
              const failed = row.checks.find((c) => !c.ok)
              return (
                <Fragment key={row.user_id}>
                  <tr>
                    <td>
                      {row.full_name || row.username} <span className="muted">@{row.username}</span>
                    </td>
                    <td>{row.host_count}</td>
                    <td>{fmt.format(row.base_diamonds)}</td>
                    <td style={{ fontWeight: 600 }}>{fmt.format(row.estimate_diamonds)}</td>
                    <td style={{ fontSize: 12 }}>
                      {nextLevelText(row.current_level, row.current_rate_bps, row.next_tier_min, row.next_rate_bps, row.remaining)}
                      {program && activeTeamText(row, program) ? (
                        <div className="muted">{activeTeamText(row, program)}</div>
                      ) : null}
                    </td>
                    <td>
                      {failed && program ? (
                        <span className="chip" style={{ color: 'var(--danger, #b91c1c)' }}>
                          {checkLine(failed, row, program, roles)}
                        </span>
                      ) : (
                        <span className="chip is-active">All criteria matched</span>
                      )}
                    </td>
                    <td>
                      <Button variant="ghost" onClick={() => void toggleHosts(row.user_id)}>
                        {open === row.user_id ? 'Hide' : 'Details'}
                      </Button>
                    </td>
                  </tr>
                  {open === row.user_id && program ? (
                    <tr>
                      <td colSpan={7}>
                        <div style={{ display: 'flex', flexDirection: 'column', gap: 4, marginBottom: 10 }}>
                          {row.checks.map((c) => (
                            <div
                              key={c.code}
                              style={{ fontSize: 13, color: c.ok ? 'var(--ok, #15803d)' : 'var(--danger, #b91c1c)' }}
                            >
                              {c.ok ? '✓' : '✗'} {checkLine(c, row, program, roles)}
                            </div>
                          ))}
                        </div>
                        {!hosts[row.user_id] ? (
                          <span className="muted">Loading hosts…</span>
                        ) : hosts[row.user_id].length === 0 ? (
                          <span className="muted">No counted downline members.</span>
                        ) : (
                          <table className="data-table" style={{ width: '100%' }}>
                            <thead>
                              <tr>
                                <th>Host</th>
                                <th>Diamonds</th>
                                <th>Level / next</th>
                                <th>Commission</th>
                              </tr>
                            </thead>
                            <tbody>
                              {hosts[row.user_id].map((h) => (
                                <tr key={h.user_id}>
                                  <td>
                                    {h.full_name || h.username} <span className="muted">@{h.username}</span>
                                  </td>
                                  <td>{fmt.format(h.diamonds)}</td>
                                  <td style={{ fontSize: 12 }}>
                                    {nextLevelText(h.level, h.rate_bps, h.next_tier_min, h.next_rate_bps, h.remaining)}
                                  </td>
                                  <td>{fmt.format(h.commission_diamonds)}</td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        )}
                      </td>
                    </tr>
                  ) : null}
                </Fragment>
              )
            })}
          </tbody>
        </table>
      )}
      {page?.next ? (
        <div style={{ marginTop: 10 }}>
          <Button variant="ghost" loading={loading} onClick={() => void fetchPage(page.next || '')}>
            Load more
          </Button>
        </div>
      ) : null}
    </Card>
  )
}

function ProgramEditor({
  draft,
  roles,
  onClose,
  onSaved,
  onError,
}: {
  draft: Draft
  roles: RoleView[]
  onClose: () => void
  onSaved: (msg: string) => void
  onError: (msg: string) => void
}) {
  const [d, setD] = useState<Draft>(draft)
  const [saving, setSaving] = useState(false)

  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setD((old) => ({ ...old, [k]: v }))

  const setTier = (i: number, patch: Partial<Tier>) =>
    setD((old) => ({ ...old, tiers: old.tiers.map((t, j) => (j === i ? { ...t, ...patch } : t)) }))

  const save = async () => {
    setSaving(true)
    const body = {
      label: d.label,
      enabled: d.enabled,
      role_ids: d.role_ids.map(Number).filter((id) => id > 0),
      counted_role_ids: d.counted_role_ids.map(Number).filter((id) => id > 0),
      max_depth: d.max_depth,
      period_kind: d.period_kind,
      claim_required: d.claim_required,
      auto_claim_day: d.claim_required ? d.auto_claim_day : 0,
      claim_expiry_days: d.claim_required ? d.claim_expiry_days : 0,
      source: d.source || 'gifts',
      rate_basis: d.rate_basis === 'team' ? 'team' : 'host',
      include_self: !!d.include_self,
      payout_kind: d.payout_kind === 'daily' ? 'daily' : 'period',
      level_lock: d.rate_basis === 'team' && !!d.level_lock,
      target_enabled: !!d.target_enabled,
      target_role_ids: d.target_enabled ? (d.target_role_ids || []).map(Number).filter((id) => id > 0) : [],
      target_min_diamonds: d.target_enabled ? Math.max(0, Math.floor(d.target_min_diamonds || 0)) : 0,
      tiers: d.tiers.map((t) => ({
        min_diamonds: Math.max(0, Math.floor(t.min_diamonds)),
        max_diamonds: Math.max(0, Math.floor(t.max_diamonds)),
        rate_bps: Math.max(0, Math.min(10000, Math.floor(t.rate_bps))),
        min_members: d.target_enabled ? Math.max(0, Math.floor(t.min_members || 0)) : 0,
      })),
    }
    const r = d.id
      ? await put<Program>(`/v1/admin/commission/programs/${d.id}`, body)
      : await post<Program>('/v1/admin/commission/programs', body)
    setSaving(false)
    if (!r.ok) {
      onError(r.message)
      return
    }
    onSaved(d.id ? `"${d.label}" updated. Applies to periods that close from now on.` : `"${d.label}" created.`)
  }

  return (
    <Card>
      <h2 style={{ marginTop: 0 }}>{d.id ? `Edit: ${draft.label}` : 'New program'}</h2>
      <div className="form-grid">
        <Field
          label="Label (shown in the app)"
          hint='e.g. "Agency commission" — users see this name on their commission page.'
          value={d.label}
          maxLength={80}
          onChange={(e) => set('label', e.target.value)}
        />
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Enabled</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input type="checkbox" checked={d.enabled} onChange={(e) => set('enabled', e.target.checked)} />
            <span style={{ fontSize: 13 }}>{d.enabled ? 'Running' : 'Off (nothing is paid)'}</span>
          </label>
        </label>

        <RoleChips
          label="Who earns this commission"
          help="Users holding any of these roles. Pick from your existing roles — nothing is hardcoded."
          value={d.role_ids}
          roles={roles}
          onChange={(v) => set('role_ids', v)}
        />
        <RoleChips
          label="Which downline members count (optional)"
          help="Leave empty to count every direct downline member's received gift diamonds; pick roles (e.g. Host) to count only them."
          value={d.counted_role_ids}
          roles={roles}
          onChange={(v) => set('counted_role_ids', v)}
        />

        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Period</span>
          <select
            style={selectStyle}
            value={d.period_kind}
            onChange={(e) => set('period_kind', e.target.value as Draft['period_kind'])}
          >
            <option value="month">Monthly</option>
            <option value="week">Weekly</option>
            <option value="day">Daily</option>
          </select>
          <span className="muted" style={{ fontSize: 12 }}>
            {d.payout_kind === 'daily'
              ? 'This is the level window (about 28–29 days for monthly). Commission itself credits every day.'
              : 'Commission is calculated and locked when each period ends.'}
          </span>
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Counts earnings from</span>
          <select
            style={selectStyle}
            value={d.source || 'gifts'}
            onChange={(e) => set('source', e.target.value as Draft['source'])}
          >
            <option value="gifts">{SOURCE_LABEL.gifts}</option>
            <option value="paid_contact">{SOURCE_LABEL.paid_contact}</option>
            <option value="both">{SOURCE_LABEL.both}</option>
          </select>
          <span className="muted" style={{ fontSize: 12 }}>
            The downline base the levels are applied to: gift diamonds received, paid chat &amp; call earnings, or
            the two added together.
          </span>
        </label>
        <Field
          label="Downline depth"
          hint="1 = direct members only. Raise to include deeper levels."
          type="number"
          min={1}
          max={10}
          value={String(d.max_depth)}
          onChange={(e) => set('max_depth', Math.max(1, Math.min(10, Math.floor(Number(e.target.value) || 1))))}
        />

        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Commission rate</span>
          <select
            style={selectStyle}
            value={d.rate_basis === 'team' ? 'team' : 'host'}
            onChange={(e) => {
              const v = e.target.value as Draft['rate_basis']
              setD((old) => ({ ...old, rate_basis: v, level_lock: v === 'team' ? old.level_lock : false }))
            }}
          >
            <option value="team">One team rate (Agency) — every host + own ID use the same %</option>
            <option value="host">Per-host rate — each member&apos;s own diamonds pick a band</option>
          </select>
          <span className="muted" style={{ fontSize: 12 }}>
            Team rate fixes the bug where one big host paid 20% and the rest of the same agency paid 4%. Other roles
            (OT manager, …) can stay on per-host if that is their policy.
          </span>
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Own ID sending</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input type="checkbox" checked={!!d.include_self} onChange={(e) => set('include_self', e.target.checked)} />
            <span style={{ fontSize: 13 }}>
              {d.include_self
                ? 'Count sending that lands on this earner’s own ID (Agency ID) at the same rate'
                : 'Only downline hosts count — sending to the earner’s own ID is ignored'}
            </span>
          </label>
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>When commission is paid</span>
          <select
            style={selectStyle}
            value={d.payout_kind === 'daily' ? 'daily' : 'period'}
            onChange={(e) => set('payout_kind', e.target.value as Draft['payout_kind'])}
          >
            <option value="daily">Every day — yesterday’s sending × current level, after the day closes</option>
            <option value="period">When the period ends — one snapshot for the whole window</option>
          </select>
        </label>
        {d.rate_basis === 'team' ? (
          <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Keep level for the period</span>
            <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
              <input type="checkbox" checked={!!d.level_lock} onChange={(e) => set('level_lock', e.target.checked)} />
              <span style={{ fontSize: 13 }}>
                {d.level_lock
                  ? 'Pay this window at last window’s level. If the target is missed, the level drops next window.'
                  : 'Rate follows this window’s team total as it climbs (still one rate for every host)'}
              </span>
            </label>
          </label>
        ) : null}

        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>How diamonds arrive</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input
              type="checkbox"
              checked={d.claim_required}
              onChange={(e) => set('claim_required', e.target.checked)}
            />
            <span style={{ fontSize: 13 }}>
              {d.claim_required
                ? 'User claims in the app (diamonds credit on claim)'
                : d.payout_kind === 'daily'
                  ? 'Direct credit: yesterday’s commission lands in the wallet after the day closes'
                  : 'Direct credit: diamonds land automatically when the period closes'}
            </span>
          </label>
        </label>
        {d.claim_required ? (
          <>
            <Field
              label="Auto-claim day of month (0 = off)"
              hint="If set, unclaimed commission is credited automatically on this day."
              type="number"
              min={0}
              max={31}
              value={String(d.auto_claim_day)}
              onChange={(e) => set('auto_claim_day', Math.max(0, Math.min(31, Math.floor(Number(e.target.value) || 0))))}
            />
            <Field
              label="Claim expiry in days (0 = never)"
              hint="A pending claim older than this expires and is no longer payable."
              type="number"
              min={0}
              max={3650}
              value={String(d.claim_expiry_days)}
              onChange={(e) =>
                set('claim_expiry_days', Math.max(0, Math.min(3650, Math.floor(Number(e.target.value) || 0))))
              }
            />
          </>
        ) : null}
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6, gridColumn: '1 / -1' }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Active team target (optional)</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input
              type="checkbox"
              checked={!!d.target_enabled}
              onChange={(e) => set('target_enabled', e.target.checked)}
            />
            <span style={{ fontSize: 13 }}>
              {d.target_enabled
                ? 'Each level also needs a number of active downline members — the app shows a progress bar toward the next one'
                : 'Off — levels are reached on team diamonds alone (current behaviour)'}
            </span>
          </label>
        </label>
        {d.target_enabled ? (
          <>
            <RoleChips
              label="Which members count toward the target"
              help="Leave empty to count every downline member; pick roles (e.g. Host) to count only those. This is separate from which members' diamonds the commission is paid on."
              value={d.target_role_ids || []}
              roles={roles}
              onChange={(v) => set('target_role_ids', v)}
            />
            <Field
              label="Diamonds to count a member as active (0 = not required)"
              hint="A member counts toward the target only if they received at least this much in the period. Set 0 for roles whose activity is not judged by receiving — then every live member counts."
              type="number"
              min={0}
              step={1}
              value={String(d.target_min_diamonds || 0)}
              onChange={(e) =>
                set('target_min_diamonds', Math.max(0, Math.floor(Number(e.target.value) || 0)))
              }
            />
          </>
        ) : null}
      </div>

      <h3>Levels</h3>
      <p className="muted" style={{ fontSize: 13, marginTop: 0 }}>
        {d.rate_basis !== 'team'
          ? 'Each downline host lands in one level by their own period diamonds; that host is paid that level’s rate. Levels must not overlap. Min can be 0. Max 0 = no upper limit.'
          : 'The earner’s TEAM total (all counted hosts, plus own ID if enabled) lands in one level. Every host and own-ID sending is paid that same percentage. Levels must not overlap. Min can be 0. Max 0 = no upper limit. Example: 0 – 4,000,000 at 12%; 4,000,001 – 10,000,000 at 15% — if the agency is on 15%, every host pays 15%.'}
      </p>
      {d.target_enabled ? (
        <p className="muted" style={{ fontSize: 13, marginTop: 0 }}>
          Levels are climbed in order, so active members must not go down as levels go up. An earner whose diamonds
          reach level 3 but whose active team only meets level 2 is paid at level 2 — they are never dropped to 0.
          Missing level 1&apos;s member count pays nothing.
        </p>
      ) : null}
      <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
        {d.tiers.map((t, i) => (
          <div key={i} style={{ display: 'flex', gap: 8, alignItems: 'flex-end', flexWrap: 'wrap' }}>
            <Field
              label={`Level ${i + 1} min diamonds`}
              hint="0 is allowed."
              type="number"
              min={0}
              step={1}
              value={String(t.min_diamonds)}
              onChange={(e) => setTier(i, { min_diamonds: Math.max(0, Math.floor(Number(e.target.value) || 0)) })}
            />
            <Field
              label="Max diamonds (0 = no cap)"
              type="number"
              min={0}
              step={1}
              value={String(t.max_diamonds)}
              onChange={(e) => setTier(i, { max_diamonds: Math.max(0, Math.floor(Number(e.target.value) || 0)) })}
            />
            <Field
              label="Rate %"
              type="number"
              min={0}
              max={100}
              value={String(t.rate_bps / 100)}
              onChange={(e) =>
                setTier(i, { rate_bps: Math.max(0, Math.min(10000, Math.round((Number(e.target.value) || 0) * 100))) })
              }
            />
            {d.target_enabled ? (
              <Field
                label="Active members"
                hint="0 = no member condition on this level."
                type="number"
                min={0}
                step={1}
                value={String(t.min_members || 0)}
                onChange={(e) => setTier(i, { min_members: Math.max(0, Math.floor(Number(e.target.value) || 0)) })}
              />
            ) : null}
            <Button variant="ghost" onClick={() => set('tiers', d.tiers.filter((_, j) => j !== i))}>
              Remove
            </Button>
          </div>
        ))}
      </div>
      <div style={{ marginTop: 8 }}>
        <Button
          variant="ghost"
          onClick={() => {
            const last = d.tiers[d.tiers.length - 1]
            const nextMin = last && last.max_diamonds > 0 ? last.max_diamonds + 1 : 0
            set('tiers', [
              ...d.tiers,
              { min_diamonds: nextMin, max_diamonds: 0, rate_bps: 1000, min_members: last?.min_members || 0 },
            ])
          }}
        >
          Add level
        </Button>
      </div>

      <div className="form-actions" style={{ marginTop: 16 }}>
        <Button loading={saving} onClick={() => void save()}>
          {d.id ? 'Save changes' : 'Create program'}
        </Button>{' '}
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
      </div>
    </Card>
  )
}

function RoleChips({
  label,
  help,
  value,
  roles,
  onChange,
}: {
  label: string
  help: string
  value: number[]
  roles: RoleView[]
  onChange: (v: number[]) => void
}) {
  const selected = useMemo(() => new Set(value.map(Number)), [value])
  const toggle = (id: number) => {
    const next = new Set(selected)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    onChange([...next].sort((a, b) => a - b))
  }
  return (
    <label style={{ display: 'flex', flexDirection: 'column', gap: 6, gridColumn: '1 / -1' }}>
      <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>{label}</span>
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
        {roles.map((r) => (
          <button
            key={r.id}
            type="button"
            className={`chip${selected.has(r.id) ? ' is-active' : ''}`}
            style={{
              cursor: 'pointer',
              border: selected.has(r.id) ? '1px solid var(--brand, #4f46e5)' : '1px solid var(--line)',
              background: selected.has(r.id) ? 'var(--brand-soft, #eef2ff)' : 'var(--surface)',
              borderRadius: 999,
              padding: '4px 12px',
              fontSize: 13,
            }}
            onClick={() => toggle(r.id)}
          >
            {r.title || r.name} <span className="muted">#{r.id}</span>
          </button>
        ))}
        {roles.length === 0 ? <span className="muted">No roles loaded.</span> : null}
      </div>
      <span className="muted" style={{ fontSize: 12 }}>
        {help}
      </span>
    </label>
  )
}

function PeriodsCard({ programs }: { programs: Program[] }) {
  const [periods, setPeriods] = useState<Period[]>([])
  const [programID, setProgramID] = useState('')
  const [status, setStatus] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState('')
  const [hosts, setHosts] = useState<Record<string, PeriodHost[]>>({})

  const load = useCallback(async () => {
    setLoading(true)
    const q = new URLSearchParams()
    if (programID) q.set('program_id', programID)
    if (status) q.set('status', status)
    const r = await get<{ periods: Period[] }>(`/v1/admin/commission/periods?${q.toString()}`)
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setPeriods(r.data.periods || [])
  }, [programID, status])

  useEffect(() => {
    void load()
  }, [load])

  const toggleHosts = async (id: string) => {
    if (open === id) {
      setOpen('')
      return
    }
    setOpen(id)
    if (!hosts[id]) {
      const r = await get<{ hosts: PeriodHost[] }>(`/v1/admin/commission/periods/${id}/hosts`)
      if (r.ok) setHosts((old) => ({ ...old, [id]: r.data.hosts || [] }))
    }
  }

  return (
    <Card>
      <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
        <h2 style={{ margin: 0, flex: 1 }}>Finalized periods</h2>
        <select style={selectStyle} value={programID} onChange={(e) => setProgramID(e.target.value)}>
          <option value="">All programs</option>
          {programs.map((p) => (
            <option key={p.id} value={p.id}>
              {p.label}
            </option>
          ))}
        </select>
        <select style={selectStyle} value={status} onChange={(e) => setStatus(e.target.value)}>
          <option value="">All statuses</option>
          <option value="claimable">Claimable</option>
          <option value="claimed">Claimed</option>
          <option value="paid">Paid</option>
          <option value="expired">Expired</option>
        </select>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {loading ? (
        <PageLoader label="Loading periods…" />
      ) : periods.length === 0 ? (
        <p className="muted">
          No finalized periods match. A period appears here once it closes and settles; until then, see Live
          progress above for the running numbers.
        </p>
      ) : (
        <table className="data-table" style={{ width: '100%' }}>
          <thead>
            <tr>
              <th>Period</th>
              <th>Program</th>
              <th>User</th>
              <th>Hosts</th>
              <th>Base diamonds</th>
              <th>Commission</th>
              <th>Status</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {periods.map((p) => (
              <Fragment key={p.id}>
                <tr>
                  <td>{p.period_key}</td>
                  <td>{p.label}</td>
                  <td>#{p.user_id}</td>
                  <td>{p.host_count}</td>
                  <td>{fmt.format(p.base_diamonds)}</td>
                  <td style={{ fontWeight: 600 }}>{fmt.format(p.commission_diamonds)}</td>
                  <td>
                    <span className="chip">{p.status}</span>
                  </td>
                  <td>
                    <Button variant="ghost" onClick={() => void toggleHosts(p.id)}>
                      {open === p.id ? 'Hide hosts' : 'Hosts'}
                    </Button>
                  </td>
                </tr>
                {open === p.id ? (
                  <tr>
                    <td colSpan={8}>
                      {!hosts[p.id] ? (
                        <span className="muted">Loading…</span>
                      ) : hosts[p.id].length === 0 ? (
                        <span className="muted">No host rows.</span>
                      ) : (
                        <table className="data-table" style={{ width: '100%' }}>
                          <thead>
                            <tr>
                              <th>Host</th>
                              <th>Diamonds</th>
                              <th>Rate</th>
                              <th>Commission</th>
                            </tr>
                          </thead>
                          <tbody>
                            {hosts[p.id].map((h) => (
                              <tr key={h.user_id}>
                                <td>
                                  {h.full_name || h.username} <span className="muted">@{h.username}</span>
                                </td>
                                <td>{fmt.format(h.diamonds)}</td>
                                <td>{pct(h.rate_bps)}</td>
                                <td>{fmt.format(h.commission_diamonds)}</td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      )}
                    </td>
                  </tr>
                ) : null}
              </Fragment>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  )
}
