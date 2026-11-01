import { Fragment, useCallback, useEffect, useMemo, useState, type CSSProperties } from 'react'
import { del, get, post, put } from '../lib/api'
import { rolesApi, type RoleView } from '../lib/roles'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

/**
 * Role commission programs: users holding the picked roles earn a
 * percentage of the gift diamonds their downline hosts receive each period.
 * The commission is platform-funded extra — hosts always keep 100% of their
 * gifts. Edits here only shape periods that close later; finalized periods
 * are immutable snapshots.
 */

type Tier = {
  id?: string
  min_diamonds: number
  max_diamonds: number
  rate_bps: number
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

type Draft = Omit<Program, 'id'> & { id?: string }

const emptyDraft = (): Draft => ({
  label: '',
  enabled: false,
  role_ids: [],
  counted_role_ids: [],
  max_depth: 1,
  period_kind: 'month',
  claim_required: true,
  auto_claim_day: 0,
  claim_expiry_days: 0,
  source: 'gifts',
  tiers: [{ min_diamonds: 0, max_diamonds: 0, rate_bps: 1000 }],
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
            Pay users holding selected roles a percentage of the gift diamonds their downline hosts receive each
            period. Hosts always keep 100% of their gifts — the commission is extra, funded by the platform. Edits
            apply to future periods only; already-finalized periods never change.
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
                  <td>
                    {p.tiers.map((t) => (
                      <div key={`${t.min_diamonds}-${t.max_diamonds}`} style={{ whiteSpace: 'nowrap', fontSize: 12 }}>
                        {fmt.format(t.min_diamonds)} – {t.max_diamonds === 0 ? '∞' : fmt.format(t.max_diamonds)} →{' '}
                        {pct(t.rate_bps)}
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
      counted_role_ids: d.counted_role_ids.map(Number).filter((id) => id > 0),
      max_depth: d.max_depth,
      period_kind: d.period_kind,
      claim_required: d.claim_required,
      auto_claim_day: d.claim_required ? d.auto_claim_day : 0,
      claim_expiry_days: d.claim_required ? d.claim_expiry_days : 0,
      source: d.source || 'gifts',
      tiers: d.tiers.map((t) => ({
        min_diamonds: Math.max(0, Math.floor(t.min_diamonds)),
        max_diamonds: Math.max(0, Math.floor(t.max_diamonds)),
        rate_bps: Math.max(0, Math.min(10000, Math.floor(t.rate_bps))),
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
            Commission is calculated and locked when each period ends.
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
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Payout mode</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input
              type="checkbox"
              checked={d.claim_required}
              onChange={(e) => set('claim_required', e.target.checked)}
            />
            <span style={{ fontSize: 13 }}>
              {d.claim_required
                ? 'User claims in the app (diamonds credit on claim)'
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
      </div>

      <h3>Levels</h3>
      <p className="muted" style={{ fontSize: 13, marginTop: 0 }}>
        Each downline host lands in one level by their own period diamonds; the level's rate is paid on that host's
        amount. Levels must not overlap. Min can be 0. Max 0 = no upper limit. Example: 0 – 4,000,000 at 12%;
        4,000,001 – 10,000,000 at 15%.
      </p>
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
            set('tiers', [...d.tiers, { min_diamonds: nextMin, max_diamonds: 0, rate_bps: 1000 }])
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
        <p className="muted">No finalized periods match. Periods appear after their first period closes.</p>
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
