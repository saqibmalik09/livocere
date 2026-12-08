import { Fragment, useCallback, useEffect, useMemo, useState, type CSSProperties } from 'react'
import { del, get, post, put } from '../lib/api'
import { rolesApi, type RoleView } from '../lib/roles'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

/**
 * Target salary: a fixed diamond amount when a downline of picked roles
 * hits a simple bar. In one team (e.g. Agency), X members (e.g. Hosts)
 * received Y diamonds together → that team is Active. Hit this many Active
 * teams → this salary. Not a percentage — that stays on Role commissions.
 * Roles are always picked from the existing list.
 */

type Tier = {
  id?: string
  min_units: number
  min_active: number
  amount: number
}

type Program = {
  id: string
  label: string
  enabled: boolean
  role_ids: number[]
  unit_role_ids: number[]
  member_role_ids: number[]
  unit_depth: number
  member_depth: number
  min_members: number
  min_diamonds: number
  period_kind: 'day' | 'week' | 'month'
  source?: 'gifts' | 'paid_contact' | 'both'
  claim_required: boolean
  auto_claim_day: number
  claim_expiry_days: number
  archived_at?: string
  tiers: Tier[]
}

type Period = {
  id: string
  program_id: string
  user_id: string
  period_key: string
  label: string
  unit_count: number
  active_count: number
  diamonds: number
  amount: number
  status: string
  finalized_at: string
}

type PeriodUnit = {
  user_id: string
  username: string
  full_name: string
  members: number
  diamonds: number
  active: boolean
}

type LiveRow = {
  user_id: string
  username: string
  full_name: string
  matched_role_ids: number[]
  unit_count: number
  active_count: number
  diamonds: number
  amount: number
  current_level: number
  need_active: number
}

type LivePage = {
  period_key: string
  counts_from: string
  rows: LiveRow[]
  next?: string
}

type Draft = Omit<Program, 'id'> & { id?: string }

const SOURCE_LABEL: Record<string, string> = {
  gifts: 'Gift diamonds',
  paid_contact: 'Paid chat & calls',
  both: 'Gifts + paid chat & calls',
}

const emptyDraft = (): Draft => ({
  label: '',
  enabled: false,
  role_ids: [],
  unit_role_ids: [],
  member_role_ids: [],
  unit_depth: 5,
  member_depth: 1,
  min_members: 3,
  min_diamonds: 0,
  period_kind: 'month',
  source: 'gifts',
  claim_required: true,
  auto_claim_day: 0,
  claim_expiry_days: 0,
  tiers: [{ min_units: 0, min_active: 1, amount: 0 }],
})

const selectStyle: CSSProperties = {
  height: 36,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 10px',
  background: 'var(--surface)',
  fontSize: 13,
}

const fmt = new Intl.NumberFormat('en-US')

const roleTitle = (roles: RoleView[], id: number) => {
  const r = roles.find((x) => x.id === Number(id))
  return r?.title || r?.name || `#${id}`
}

const names = (roles: RoleView[], ids: number[]) =>
  ids.length === 0 ? 'any' : ids.map((id) => roleTitle(roles, id)).join(', ')

export function SettingsSalaryPage() {
  const [programs, setPrograms] = useState<Program[]>([])
  const [roles, setRoles] = useState<RoleView[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [draft, setDraft] = useState<Draft | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    const [r, rr] = await Promise.all([
      get<{ programs: Program[] }>('/v1/admin/salary/programs'),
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
    const r = await del(`/v1/admin/salary/programs/${p.id}`)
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
        <PageLoader label="Loading salary programs…" />
      </div>
    )
  }

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Target salary</h1>
          <p>
            A fixed diamond amount — not a percentage. In one team (pick the role, e.g. Agency), X members
            (pick the role, e.g. Host) received Y diamonds together this period → that team is Active. Hit
            this many Active teams → this salary. Pick who earns from the existing roles. Commission stays
            on Role commissions.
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
          <p className="muted">No programs yet. Create one: who earns, what a team is, X hosts, Y diamonds, salary amount.</p>
        ) : (
          <table className="data-table" style={{ width: '100%' }}>
            <thead>
              <tr>
                <th>Program</th>
                <th>Who earns</th>
                <th>Active team</th>
                <th>Salary</th>
                <th>Period</th>
                <th>Claim</th>
                <th>Status</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {programs.map((p) => (
                <tr key={p.id}>
                  <td style={{ fontWeight: 600 }}>{p.label}</td>
                  <td>{names(roles, p.role_ids)}</td>
                  <td style={{ fontSize: 12 }}>
                    {p.min_members} {names(roles, p.member_role_ids)} in one {names(roles, p.unit_role_ids)}
                    {p.min_diamonds > 0 ? ` · ${fmt.format(p.min_diamonds)} together` : ''}
                  </td>
                  <td>
                    {p.tiers.map((t) => (
                      <div key={`${t.min_active}-${t.amount}`} style={{ whiteSpace: 'nowrap', fontSize: 12 }}>
                        {t.min_active} active → {fmt.format(t.amount)}
                      </div>
                    ))}
                  </td>
                  <td>
                    {p.period_kind}
                    <div className="muted" style={{ fontSize: 11 }}>
                      {SOURCE_LABEL[p.source || 'gifts']}
                    </div>
                  </td>
                  <td style={{ fontSize: 12 }}>
                    {p.claim_required ? (
                      <>
                        In-app claim
                        {p.auto_claim_day > 0 ? <div>auto on day {p.auto_claim_day}</div> : null}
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
      unit_role_ids: d.unit_role_ids.map(Number).filter((id) => id > 0),
      member_role_ids: d.member_role_ids.map(Number).filter((id) => id > 0),
      unit_depth: d.unit_depth,
      member_depth: d.member_depth,
      min_members: Math.max(0, Math.floor(d.min_members)),
      min_diamonds: Math.max(0, Math.floor(d.min_diamonds)),
      period_kind: d.period_kind,
      source: d.source || 'gifts',
      claim_required: d.claim_required,
      auto_claim_day: d.claim_required ? d.auto_claim_day : 0,
      claim_expiry_days: d.claim_required ? d.claim_expiry_days : 0,
      tiers: d.tiers.map((t) => ({
        min_units: Math.max(0, Math.floor(t.min_units || 0)),
        min_active: Math.max(0, Math.floor(t.min_active || 0)),
        amount: Math.max(0, Math.floor(t.amount || 0)),
      })),
    }
    const r = d.id
      ? await put<Program>(`/v1/admin/salary/programs/${d.id}`, body)
      : await post<Program>('/v1/admin/salary/programs', body)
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
          hint='e.g. "Manager salary" — users see this name on their Salary page.'
          value={d.label}
          maxLength={80}
          onChange={(e) => set('label', e.target.value)}
        />
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Enabled</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input type="checkbox" checked={d.enabled} onChange={(e) => set('enabled', e.target.checked)} />
            Run this program
          </label>
        </label>

        <RoleChips
          label="Who earns this salary"
          help="Pick existing roles. A person only sees this program if they hold one of these."
          value={d.role_ids}
          roles={roles}
          onChange={(v) => set('role_ids', v)}
        />
        <RoleChips
          label="What a team is"
          help="e.g. Agency. Empty = every downline seat is a team."
          value={d.unit_role_ids}
          roles={roles}
          onChange={(v) => set('unit_role_ids', v)}
        />
        <RoleChips
          label="Who inside a team counts (hosts)"
          help="e.g. Host. Empty = everyone inside the team counts."
          value={d.member_role_ids}
          roles={roles}
          onChange={(v) => set('member_role_ids', v)}
        />

        <Field
          label="X — hosts per team"
          hint="How many of those hosts one team needs. 0 = skip the headcount check."
          type="number"
          min={0}
          max={100000}
          value={String(d.min_members)}
          onChange={(e) => set('min_members', Math.max(0, Math.min(100000, Math.floor(Number(e.target.value) || 0))))}
        />
        <Field
          label="Y — diamonds those hosts received together"
          hint="The hosts in one team add up to this. 0 = skip the diamond check."
          type="number"
          min={0}
          value={String(d.min_diamonds)}
          onChange={(e) => set('min_diamonds', Math.max(0, Math.floor(Number(e.target.value) || 0)))}
        />
        <Field
          label="Team depth"
          hint="How far down from the earner a team can sit. 1 = direct only."
          type="number"
          min={1}
          max={10}
          value={String(d.unit_depth)}
          onChange={(e) => set('unit_depth', Math.max(1, Math.min(10, Math.floor(Number(e.target.value) || 1))))}
        />
        <Field
          label="Host depth inside a team"
          hint="0 = the team itself counts as a member. 1 = the team plus its direct hosts."
          type="number"
          min={0}
          max={10}
          value={String(d.member_depth)}
          onChange={(e) => set('member_depth', Math.max(0, Math.min(10, Math.floor(Number(e.target.value) || 0))))}
        />

        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Period</span>
          <select
            style={selectStyle}
            value={d.period_kind}
            onChange={(e) => set('period_kind', e.target.value as Draft['period_kind'])}
          >
            <option value="day">Day</option>
            <option value="week">Week</option>
            <option value="month">Month</option>
          </select>
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>What counts toward Y</span>
          <select
            style={selectStyle}
            value={d.source || 'gifts'}
            onChange={(e) => set('source', e.target.value as Draft['source'])}
          >
            <option value="gifts">Gift diamonds</option>
            <option value="paid_contact">Paid chat & calls</option>
            <option value="both">Gifts + paid chat & calls</option>
          </select>
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Payout</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input type="checkbox" checked={d.claim_required} onChange={(e) => set('claim_required', e.target.checked)} />
            User claims in the app (off = credit the wallet when the period closes)
          </label>
        </label>
        {d.claim_required ? (
          <>
            <Field
              label="Auto-claim day of month (0 = off)"
              type="number"
              min={0}
              max={31}
              value={String(d.auto_claim_day)}
              onChange={(e) => set('auto_claim_day', Math.max(0, Math.min(31, Math.floor(Number(e.target.value) || 0))))}
            />
            <Field
              label="Claim expires after days (0 = never)"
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
      </div>

      <h3 style={{ marginBottom: 8 }}>Salary amount</h3>
      <p className="muted" style={{ marginTop: 0, fontSize: 13 }}>
        One step is enough: “10 Active teams → 50,000 diamonds”. Extra rows are optional ladders.
      </p>
      {d.tiers.map((t, i) => (
        <div key={i} className="form-grid" style={{ marginBottom: 8 }}>
          <Field
            label="Active teams needed"
            type="number"
            min={0}
            value={String(t.min_active)}
            onChange={(e) => setTier(i, { min_active: Math.max(0, Math.floor(Number(e.target.value) || 0)) })}
          />
          <Field
            label="Teams needed (0 = ignore)"
            type="number"
            min={0}
            value={String(t.min_units)}
            onChange={(e) => setTier(i, { min_units: Math.max(0, Math.floor(Number(e.target.value) || 0)) })}
          />
          <Field
            label="Salary (diamonds)"
            type="number"
            min={0}
            value={String(t.amount)}
            onChange={(e) => setTier(i, { amount: Math.max(0, Math.floor(Number(e.target.value) || 0)) })}
          />
          {d.tiers.length > 1 ? (
            <div style={{ display: 'flex', alignItems: 'flex-end' }}>
              <Button
                variant="ghost"
                onClick={() => setD((old) => ({ ...old, tiers: old.tiers.filter((_, j) => j !== i) }))}
              >
                Remove
              </Button>
            </div>
          ) : null}
        </div>
      ))}
      {d.tiers.length < 20 ? (
        <Button
          variant="ghost"
          onClick={() =>
            setD((old) => ({
              ...old,
              tiers: [...old.tiers, { min_units: 0, min_active: (old.tiers[old.tiers.length - 1]?.min_active || 0) + 1, amount: 0 }],
            }))
          }
        >
          Add salary step
        </Button>
      ) : null}

      <div style={{ display: 'flex', gap: 8, marginTop: 16 }}>
        <Button onClick={() => void save()} loading={saving} disabled={!d.label.trim() || d.role_ids.length === 0}>
          Save
        </Button>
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

function LiveProgressCard({ programs, roles }: { programs: Program[]; roles: RoleView[] }) {
  const running = useMemo(() => programs.filter((p) => !p.archived_at), [programs])
  const [programID, setProgramID] = useState('')
  const [page, setPage] = useState<LivePage | null>(null)
  const [rows, setRows] = useState<LiveRow[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState('')
  const [units, setUnits] = useState<Record<string, PeriodUnit[]>>({})

  const picked = programID || running[0]?.id || ''

  const load = useCallback(async () => {
    if (!picked) {
      setPage(null)
      setRows([])
      return
    }
    setLoading(true)
    const r = await get<LivePage>(`/v1/admin/salary/programs/${picked}/live`)
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setPage(r.data)
    setRows(r.data.rows || [])
  }, [picked])

  useEffect(() => {
    void load()
  }, [load])

  const more = async () => {
    if (!picked || !page?.next) return
    const r = await get<LivePage>(`/v1/admin/salary/programs/${picked}/live?after=${page.next}`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setPage(r.data)
    setRows((old) => [...old, ...(r.data.rows || [])])
  }

  const toggleUnits = async (userID: string) => {
    if (open === userID) {
      setOpen('')
      return
    }
    setOpen(userID)
    if (units[userID]) return
    const r = await get<{ units: PeriodUnit[] }>(`/v1/admin/salary/programs/${picked}/live/${userID}/units`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setUnits((old) => ({ ...old, [userID]: r.data.units || [] }))
  }

  return (
    <Card>
      <div className="page-head" style={{ marginBottom: 12 }}>
        <div>
          <h2 style={{ margin: 0 }}>Live progress</h2>
          <p className="muted" style={{ margin: '4px 0 0' }}>
            Running numbers for this period{page?.period_key ? ` (${page.period_key})` : ''}.
            {page?.counts_from ? ` Counting since ${page.counts_from}.` : ''}
          </p>
        </div>
        <select style={selectStyle} value={picked} onChange={(e) => setProgramID(e.target.value)}>
          {running.map((p) => (
            <option key={p.id} value={p.id}>
              {p.label}
            </option>
          ))}
        </select>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {loading ? (
        <PageLoader label="Loading live progress…" />
      ) : rows.length === 0 ? (
        <p className="muted">Nobody matching this program yet.</p>
      ) : (
        <table className="data-table" style={{ width: '100%' }}>
          <thead>
            <tr>
              <th>Person</th>
              <th>Role</th>
              <th>Teams</th>
              <th>Active</th>
              <th>Salary</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <Fragment key={row.user_id}>
                <tr>
                  <td>
                    {row.full_name || row.username} <span className="muted">@{row.username}</span>
                  </td>
                  <td>{row.matched_role_ids.map((id) => roleTitle(roles, id)).join(', ')}</td>
                  <td>{fmt.format(row.unit_count)}</td>
                  <td>
                    {fmt.format(row.active_count)}
                    {row.need_active > 0 ? <span className="muted"> · need {row.need_active} more</span> : null}
                  </td>
                  <td style={{ fontWeight: 600 }}>{fmt.format(row.amount)}</td>
                  <td>
                    <Button variant="ghost" onClick={() => void toggleUnits(row.user_id)}>
                      {open === row.user_id ? 'Hide teams' : 'Teams'}
                    </Button>
                  </td>
                </tr>
                {open === row.user_id ? (
                  <tr>
                    <td colSpan={6}>
                      {!units[row.user_id] ? (
                        <span className="muted">Loading…</span>
                      ) : units[row.user_id].length === 0 ? (
                        <span className="muted">No teams.</span>
                      ) : (
                        <table className="data-table" style={{ width: '100%' }}>
                          <thead>
                            <tr>
                              <th>Team</th>
                              <th>Hosts</th>
                              <th>Diamonds</th>
                              <th>Active</th>
                            </tr>
                          </thead>
                          <tbody>
                            {units[row.user_id].map((u) => (
                              <tr key={u.user_id}>
                                <td>
                                  {u.full_name || u.username} <span className="muted">@{u.username}</span>
                                </td>
                                <td>{fmt.format(u.members)}</td>
                                <td>{fmt.format(u.diamonds)}</td>
                                <td>{u.active ? 'Yes' : 'No'}</td>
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
      {page?.next ? (
        <div style={{ marginTop: 12 }}>
          <Button variant="ghost" onClick={() => void more()}>
            Load more
          </Button>
        </div>
      ) : null}
    </Card>
  )
}

function PeriodsCard({ programs }: { programs: Program[] }) {
  const [periods, setPeriods] = useState<Period[]>([])
  const [programID, setProgramID] = useState('')
  const [status, setStatus] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState('')
  const [units, setUnits] = useState<Record<string, PeriodUnit[]>>({})

  const load = useCallback(async () => {
    setLoading(true)
    const q = new URLSearchParams()
    if (programID) q.set('program_id', programID)
    if (status) q.set('status', status)
    const r = await get<{ periods: Period[] }>(`/v1/admin/salary/periods?${q.toString()}`)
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

  const toggleUnits = async (id: string) => {
    if (open === id) {
      setOpen('')
      return
    }
    setOpen(id)
    if (units[id]) return
    const r = await get<{ units: PeriodUnit[] }>(`/v1/admin/salary/periods/${id}/units`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setUnits((old) => ({ ...old, [id]: r.data.units || [] }))
  }

  return (
    <Card>
      <div className="page-head" style={{ marginBottom: 12 }}>
        <div>
          <h2 style={{ margin: 0 }}>Closed periods</h2>
        </div>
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
        <p className="muted">No finalized periods match. A period appears here once it closes and settles.</p>
      ) : (
        <table className="data-table" style={{ width: '100%' }}>
          <thead>
            <tr>
              <th>Period</th>
              <th>Program</th>
              <th>User</th>
              <th>Active</th>
              <th>Salary</th>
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
                  <td>
                    {fmt.format(p.active_count)} / {fmt.format(p.unit_count)}
                  </td>
                  <td style={{ fontWeight: 600 }}>{fmt.format(p.amount)}</td>
                  <td>
                    <span className="chip">{p.status}</span>
                  </td>
                  <td>
                    <Button variant="ghost" onClick={() => void toggleUnits(p.id)}>
                      {open === p.id ? 'Hide teams' : 'Teams'}
                    </Button>
                  </td>
                </tr>
                {open === p.id ? (
                  <tr>
                    <td colSpan={7}>
                      {!units[p.id] ? (
                        <span className="muted">Loading…</span>
                      ) : units[p.id].length === 0 ? (
                        <span className="muted">No team rows.</span>
                      ) : (
                        <table className="data-table" style={{ width: '100%' }}>
                          <thead>
                            <tr>
                              <th>Team</th>
                              <th>Hosts</th>
                              <th>Diamonds</th>
                              <th>Active</th>
                            </tr>
                          </thead>
                          <tbody>
                            {units[p.id].map((u) => (
                              <tr key={u.user_id}>
                                <td>
                                  {u.full_name || u.username} <span className="muted">@{u.username}</span>
                                </td>
                                <td>{fmt.format(u.members)}</td>
                                <td>{fmt.format(u.diamonds)}</td>
                                <td>{u.active ? 'Yes' : 'No'}</td>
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
