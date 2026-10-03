import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, Route, Routes, useNavigate, useParams } from 'react-router-dom'
import { del, get, patch, post } from '../lib/api'
import { Button } from '../ui/Button'
import { Card, Field, TextArea } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { fmtClock, fmtMs } from './LiveTime'
import { StatusPill } from './LiveRewards'

/**
 * Campaign editor. The vocabulary (roles, modes, periods, conditions,
 * limits) comes from the server; the operator composes, the server
 * validates, and a version is immutable once active — changing anything
 * means a new version with an explicit change behaviour.
 */

type Vocab = {
  roles: { id: number; name: string }[]
  assets: string[]
  mode_rules: string[]
  time_requirements: string[]
  period_kinds: string[]
  reward_modes: string[]
  deliveries: string[]
  claim_rules: string[]
  change_behaviors: string[]
  conditions: { type: string; ops: string[]; windows: string[]; numeric: boolean }[]
  condition_limits: { depth: number; groups: number; leaves: number }
}

type Level = { threshold_ms: number; asset: string; amount: number; amount_cohost?: number | null; label?: string }

type Version = {
  id: string
  campaign_id: string
  version_no: number
  status: string
  effective_from?: string
  effective_to?: string
  activated_at?: string
  change_behavior: string
  reset_progress: boolean
  eligible_roles: number[]
  mode_rule: string
  time_requirement: string
  min_session_ms: number
  period_kind: string
  rolling_days: number
  include_historical: boolean
  reward_mode: string
  repeat_interval_ms: number
  repeat_asset: string
  repeat_amount: number
  repeat_amount_cohost?: number | null
  max_total: number
  max_per_day: number
  max_per_week: number
  max_per_month: number
  min_interval_ms: number
  qualification_extension_ms: number
  delivery: string
  claim_rule: string
  claim_after_ms: number
  claim_expires_ms: number
  claim_days_of_month: number[]
  claim_from?: string | null
  claim_until?: string | null
  claim_max_per_day: number
  notify_push: boolean
  notify_notice: boolean
  notify_live_toast: boolean
  notify_title: string
  notify_body: string
  conditions: unknown
  condition_types: string[]
  note: string
  created_at: string
  levels: (Level & { id?: string; level_no?: number })[]
}

type Campaign = { id: string; name: string; description: string; status: string; created_at: string; active_version?: Version }

const MIN = 60_000

const blank = (): Version => ({
  id: '',
  campaign_id: '',
  version_no: 0,
  status: 'draft',
  change_behavior: 'new_periods',
  reset_progress: false,
  eligible_roles: [1],
  mode_rule: 'combined',
  time_requirement: 'accumulated',
  min_session_ms: 0,
  period_kind: 'day',
  rolling_days: 7,
  include_historical: false,
  reward_mode: 'fixed_levels',
  repeat_interval_ms: 10 * MIN,
  repeat_asset: 'coins',
  repeat_amount: 10,
  repeat_amount_cohost: null,
  max_total: 0,
  max_per_day: 0,
  max_per_week: 0,
  max_per_month: 0,
  min_interval_ms: 0,
  qualification_extension_ms: 0,
  delivery: 'direct',
  claim_rule: 'immediate',
  claim_after_ms: 0,
  claim_expires_ms: 0,
  claim_days_of_month: [],
  claim_from: null,
  claim_until: null,
  claim_max_per_day: 0,
  notify_push: true,
  notify_notice: true,
  notify_live_toast: true,
  notify_title: '',
  notify_body: '',
  conditions: {},
  condition_types: [],
  note: '',
  created_at: '',
  levels: [{ threshold_ms: 30 * MIN, asset: 'coins', amount: 100, amount_cohost: null, label: '' }],
})

export function LiveRewardCampaigns() {
  return (
    <Routes>
      <Route index element={<CampaignList />} />
      <Route path=":id" element={<CampaignDetail />} />
      <Route path=":id/new" element={<VersionEditor />} />
      <Route path=":id/new/:fromVersion" element={<VersionEditor />} />
    </Routes>
  )
}

function useVocab() {
  const [v, setV] = useState<Vocab | null>(null)
  useEffect(() => {
    void (async () => {
      const r = await get<{ campaigns: Campaign[]; vocab: Vocab }>('/v1/admin/rewards/campaigns')
      if (r.ok) setV(r.data.vocab)
    })()
  }, [])
  return v
}

// ─── list ────────────────────────────────────────────────────────────────────

function CampaignList() {
  const navigate = useNavigate()
  const [list, setList] = useState<Campaign[] | null>(null)
  const [error, setError] = useState('')
  const [name, setName] = useState('')
  const [desc, setDesc] = useState('')
  const [busy, setBusy] = useState(false)
  const load = useCallback(async () => {
    const r = await get<{ campaigns: Campaign[] }>('/v1/admin/rewards/campaigns?archived=1')
    if (!r.ok) {
      setError(r.message)
      return
    }
    setList(r.data.campaigns || [])
  }, [])
  useEffect(() => {
    void load()
  }, [load])
  const create = async () => {
    setBusy(true)
    const r = await post<Campaign>('/v1/admin/rewards/campaigns', { name, description: desc })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    navigate(`/live-rewards/campaigns/${r.data.id}/new`)
  }
  return (
    <div>
      <div className="page-head">
        <h1>Reward campaigns</h1>
        <p>A campaign is a name; a version is the rule. Activate a version to start paying; publish a new one to change anything.</p>
      </div>
      <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', margin: '8px 0 16px' }}>
        <Link to="/live-rewards" className="status-pill" style={{ textDecoration: 'none', fontSize: 12 }}>
          ← Live rewards
        </Link>
      </div>
      {error ? <div className="form-error">{error}</div> : null}
      <Card title="New campaign">
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 2fr auto', gap: 8, alignItems: 'end' }}>
          <Field label="Name" value={name} onChange={(e) => setName(e.target.value)} />
          <Field label="Description" value={desc} onChange={(e) => setDesc(e.target.value)} />
          <Button size="sm" disabled={busy || name.trim().length === 0} onClick={() => void create()}>
            Create
          </Button>
        </div>
      </Card>
      <Card>
        {!list ? (
          <PageLoader />
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>Campaign</th>
                <th>Status</th>
                <th>Active rule</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {list.length === 0 ? (
                <tr>
                  <td colSpan={4} className="muted">
                    No campaigns yet.
                  </td>
                </tr>
              ) : (
                list.map((c) => (
                  <tr key={c.id} style={{ cursor: 'pointer' }} onClick={() => navigate(`/live-rewards/campaigns/${c.id}`)}>
                    <td>
                      <strong>{c.name}</strong>
                      <div className="muted" style={{ fontSize: 11 }}>
                        {c.description}
                      </div>
                    </td>
                    <td>
                      <StatusPill status={c.status === 'active' ? 'added' : c.status === 'archived' ? 'expired' : 'pending'} label={c.status} />
                    </td>
                    <td className="muted" style={{ fontSize: 12 }}>
                      {c.active_version ? <RuleSummary v={c.active_version} /> : 'No active version'}
                    </td>
                    <td className="muted">Open →</td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        )}
      </Card>
    </div>
  )
}

function RuleSummary({ v }: { v: Version }) {
  const roles = v.eligible_roles.map((r) => (r === 1 ? 'host' : 'cohost')).join('/')
  const reward =
    v.reward_mode === 'repeating'
      ? `${v.repeat_amount} ${v.repeat_asset} every ${fmtMs(v.repeat_interval_ms, { seconds: false })}`
      : v.levels.map((l) => `${fmtMs(l.threshold_ms, { seconds: false })}→${l.amount} ${l.asset}`).join(', ')
  return (
    <span>
      v{v.version_no} · {roles} · {v.mode_rule} · {v.time_requirement} · {v.period_kind}
      {v.period_kind === 'rolling_days' ? ` ${v.rolling_days}` : ''} · {reward} · {v.delivery}
      {v.condition_types?.length ? ` · conditions: ${v.condition_types.join(', ')}` : ''}
    </span>
  )
}

// ─── detail ──────────────────────────────────────────────────────────────────

function CampaignDetail() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const [c, setC] = useState<Campaign | null>(null)
  const [versions, setVersions] = useState<Version[]>([])
  const [error, setError] = useState('')
  const [msg, setMsg] = useState('')
  const load = useCallback(async () => {
    const r = await get<{ campaign: Campaign; versions: Version[] }>(`/v1/admin/rewards/campaigns/${id}`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setC(r.data.campaign)
    setVersions(r.data.versions || [])
  }, [id])
  useEffect(() => {
    void load()
  }, [load])

  const setStatus = async (status: string) => {
    if (status === 'archived' && !window.confirm('Archive this campaign? It becomes read-only and stops paying.')) return
    const r = await patch(`/v1/admin/rewards/campaigns/${id}`, { status })
    setMsg(r.message)
    void load()
  }
  const activate = async (v: Version) => {
    const behavior = window.prompt('Change behaviour for periods already in progress: new_periods (default), new_sessions, immediate', v.change_behavior || 'new_periods')
    if (behavior == null) return
    const r = await post(`/v1/admin/rewards/versions/${v.id}/activate`, { change_behavior: behavior.trim() || 'new_periods', reset_progress: false })
    setMsg(r.message)
    void load()
  }
  const remove = async (v: Version) => {
    if (!window.confirm(`Delete draft v${v.version_no}?`)) return
    const r = await del(`/v1/admin/rewards/versions/${v.id}`)
    setMsg(r.message)
    void load()
  }

  if (error) return <div className="form-error">{error}</div>
  if (!c) return <PageLoader />
  return (
    <div>
      <div className="page-head" style={{ display: 'flex', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
        <div style={{ flex: 1 }}>
          <h1 style={{ margin: 0 }}>{c.name}</h1>
          <p style={{ margin: 0 }}>{c.description}</p>
        </div>
        <StatusPill status={c.status === 'active' ? 'added' : c.status === 'archived' ? 'expired' : 'pending'} label={c.status} />
        {c.status === 'active' ? (
          <Button size="sm" variant="secondary" onClick={() => void setStatus('disabled')}>
            Disable
          </Button>
        ) : null}
        {c.status !== 'archived' ? (
          <Button size="sm" variant="ghost" onClick={() => void setStatus('archived')}>
            Archive
          </Button>
        ) : null}
        <Button size="sm" onClick={() => navigate(`/live-rewards/campaigns/${id}/new`)} disabled={c.status === 'archived'}>
          New version
        </Button>
      </div>
      <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', margin: '8px 0 16px' }}>
        <Link to="/live-rewards/campaigns" className="status-pill" style={{ textDecoration: 'none', fontSize: 12 }}>
          ← Campaigns
        </Link>
        <Link to={`/live-rewards/payouts?campaign_id=${id}`} className="status-pill" style={{ textDecoration: 'none', fontSize: 12 }}>
          Payouts
        </Link>
        <Link to={`/live-rewards/stats?campaign_id=${id}`} className="status-pill" style={{ textDecoration: 'none', fontSize: 12 }}>
          Daily · Weekly · Monthly
        </Link>
      </div>
      {msg ? <div className="muted" style={{ marginBottom: 8 }}>{msg}</div> : null}
      <Card title="Versions">
        {versions.length === 0 ? (
          <p className="muted">No versions yet. Create one to define the rule.</p>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>Version</th>
                <th>Rule</th>
                <th>Window</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {versions.map((v) => (
                <tr key={v.id}>
                  <td>
                    <strong>v{v.version_no}</strong>
                    <div>
                      <StatusPill status={v.status === 'active' ? 'added' : v.status === 'retired' ? 'expired' : 'pending'} label={v.status} />
                    </div>
                    {v.note ? <div className="muted" style={{ fontSize: 11 }}>{v.note}</div> : null}
                  </td>
                  <td style={{ fontSize: 12 }}>
                    <RuleSummary v={v} />
                    {v.max_total || v.max_per_day || v.max_per_week || v.max_per_month || v.min_interval_ms ? (
                      <div className="muted" style={{ fontSize: 11 }}>
                        limits: {v.max_total ? `total ${v.max_total} ` : ''}
                        {v.max_per_day ? `day ${v.max_per_day} ` : ''}
                        {v.max_per_week ? `week ${v.max_per_week} ` : ''}
                        {v.max_per_month ? `month ${v.max_per_month} ` : ''}
                        {v.min_interval_ms ? `gap ${fmtMs(v.min_interval_ms, { seconds: false })}` : ''}
                      </div>
                    ) : null}
                  </td>
                  <td className="muted" style={{ fontSize: 12, whiteSpace: 'nowrap' }}>
                    {v.effective_from ? fmtClock(v.effective_from) : '—'}
                    <br />
                    {v.effective_to ? `→ ${fmtClock(v.effective_to)}` : v.status === 'active' ? '→ now' : ''}
                    <div style={{ fontSize: 11 }}>{v.change_behavior}</div>
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    {v.status === 'validated' || v.status === 'draft' ? (
                      <>
                        <Button size="sm" onClick={() => void activate(v)} disabled={c.status === 'archived'}>
                          Activate
                        </Button>{' '}
                        <Button size="sm" variant="ghost" onClick={() => void remove(v)}>
                          Delete
                        </Button>
                      </>
                    ) : (
                      <Button size="sm" variant="ghost" onClick={() => navigate(`/live-rewards/campaigns/${id}/new/${v.id}`)}>
                        Copy to new
                      </Button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
    </div>
  )
}

// ─── editor ──────────────────────────────────────────────────────────────────

type CondLeaf = { type: string; op: string; window?: string; window_n?: number; value: unknown }
type CondGroup = { all?: CondNode[]; any?: CondNode[] }
type CondNode = CondLeaf | CondGroup

function isGroup(n: CondNode): n is CondGroup {
  return 'all' in n || 'any' in n
}

function VersionEditor() {
  const { id = '', fromVersion } = useParams()
  const navigate = useNavigate()
  const vocab = useVocab()
  const [v, setV] = useState<Version>(blank())
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [busy, setBusy] = useState(false)
  const [sim, setSim] = useState({ role: 1, audio_ms: 0, video_ms: 45 * MIN, session_ms: 45 * MIN, already_paid_ms: 0 })
  const [simOut, setSimOut] = useState<Record<string, unknown> | null>(null)

  useEffect(() => {
    if (!fromVersion) return
    void (async () => {
      const r = await get<{ versions: Version[] }>(`/v1/admin/rewards/campaigns/${id}`)
      if (!r.ok) return
      const src = r.data.versions.find((x) => x.id === fromVersion)
      if (src) setV({ ...src, id: '', status: 'draft', effective_from: undefined, effective_to: undefined, note: `Copied from v${src.version_no}` })
    })()
  }, [id, fromVersion])

  const set = <K extends keyof Version>(k: K, val: Version[K]) => setV((p) => ({ ...p, [k]: val }))
  const payload = useMemo(() => ({ ...v, levels: v.levels.map((l) => ({ ...l, amount_cohost: l.amount_cohost ?? null })) }), [v])

  const validate = async () => {
    setBusy(true)
    const r = await post<{ ok: boolean; normalized: Version; simulation?: Record<string, unknown> }>(`/v1/admin/rewards/campaigns/${id}/versions/validate`, { ...payload, simulate: sim })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      setOk('')
      return
    }
    setError('')
    setOk('Valid. ' + (r.data.simulation ? 'Simulation below.' : ''))
    setSimOut(r.data.simulation || null)
  }
  const save = async () => {
    setBusy(true)
    const r = await post<Version>(`/v1/admin/rewards/campaigns/${id}/versions`, payload)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    navigate(`/live-rewards/campaigns/${id}`)
  }

  if (!vocab) return <PageLoader />
  const roleName = (r: number) => vocab.roles.find((x) => x.id === r)?.name || String(r)
  const minutes = (ms: number) => Math.round(ms / MIN)
  const fromMinutes = (s: string) => Math.max(0, Math.round(Number(s) || 0)) * MIN

  return (
    <div>
      <div className="page-head">
        <h1>New version</h1>
        <p>Compose the rule; the server validates against its vocabulary. Nothing pays until you activate.</p>
      </div>
      <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', margin: '8px 0 16px' }}>
        <Link to={`/live-rewards/campaigns/${id}`} className="status-pill" style={{ textDecoration: 'none', fontSize: 12 }}>
          ← Campaign
        </Link>
      </div>
      {error ? <div className="form-error">{error}</div> : null}
      {ok ? <div className="muted" style={{ marginBottom: 8 }}>{ok}</div> : null}

      <Card title="Who and what counts">
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 12 }}>
          <div>
            <div className="muted" style={{ fontSize: 11, marginBottom: 4 }}>
              Eligible roles
            </div>
            {vocab.roles.map((r) => (
              <label key={r.id} style={{ display: 'inline-flex', gap: 6, marginRight: 12, alignItems: 'center' }}>
                <input
                  type="checkbox"
                  checked={v.eligible_roles.includes(r.id)}
                  onChange={(e) => set('eligible_roles', e.target.checked ? [...v.eligible_roles, r.id] : v.eligible_roles.filter((x) => x !== r.id))}
                />
                {r.name}
              </label>
            ))}
          </div>
          <Select label="Mode rule" value={v.mode_rule} options={vocab.mode_rules} onChange={(x) => set('mode_rule', x)} hint="either = audio OR video reaches; each = both must; combined = sum" />
          <Select
            label="Time requirement"
            value={v.time_requirement}
            options={vocab.time_requirements}
            onChange={(x) => {
              set('time_requirement', x)
              if (x === 'single_session') set('period_kind', 'session')
              else if (v.period_kind === 'session') set('period_kind', 'day')
            }}
          />
          {v.time_requirement === 'accumulated_with_min_session' ? (
            <Field label="Minimum session (minutes)" type="number" value={minutes(v.min_session_ms)} onChange={(e) => set('min_session_ms', fromMinutes(e.target.value))} />
          ) : null}
          <Select
            label="Period"
            value={v.period_kind}
            options={vocab.period_kinds}
            onChange={(x) => {
              set('period_kind', x)
              if (x === 'session') set('time_requirement', 'single_session')
              else if (v.time_requirement === 'single_session') set('time_requirement', 'accumulated')
            }}
            hint="Reward day/week/month follow the Live Time calendar (timezone + day start)."
          />
          {v.period_kind === 'rolling_days' ? <Field label="Rolling days" type="number" value={v.rolling_days} onChange={(e) => set('rolling_days', Number(e.target.value) || 0)} /> : null}
          <label style={{ display: 'flex', gap: 6, alignItems: 'center', alignSelf: 'end' }}>
            <input type="checkbox" checked={v.include_historical} onChange={(e) => set('include_historical', e.target.checked)} /> Count historical (backfilled) time
          </label>
        </div>
      </Card>

      <Card title="Reward">
        <div style={{ display: 'flex', gap: 6, marginBottom: 10 }}>
          {vocab.reward_modes.map((m) => (
            <Button key={m} size="sm" variant={v.reward_mode === m ? 'primary' : 'ghost'} onClick={() => set('reward_mode', m)}>
              {m === 'fixed_levels' ? 'Fixed levels' : 'Repeating'}
            </Button>
          ))}
        </div>
        {v.reward_mode === 'repeating' ? (
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))', gap: 12 }}>
            <Field label="Every (minutes)" type="number" value={minutes(v.repeat_interval_ms)} onChange={(e) => set('repeat_interval_ms', fromMinutes(e.target.value))} />
            <Select label="Asset" value={v.repeat_asset} options={vocab.assets} onChange={(x) => set('repeat_asset', x)} />
            <Field label="Amount (host)" type="number" value={v.repeat_amount} onChange={(e) => set('repeat_amount', Number(e.target.value) || 0)} />
            <Field
              label="Amount (co-host, blank = same)"
              type="number"
              value={v.repeat_amount_cohost ?? ''}
              onChange={(e) => set('repeat_amount_cohost', e.target.value === '' ? null : Number(e.target.value))}
            />
          </div>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>Minutes</th>
                <th>Asset</th>
                <th>Amount (host)</th>
                <th>Amount (co-host)</th>
                <th>Label</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {v.levels.map((l, i) => (
                <tr key={i}>
                  <td>
                    <input className="admin-context-select" type="number" value={minutes(l.threshold_ms)} onChange={(e) => set('levels', v.levels.map((x, j) => (j === i ? { ...x, threshold_ms: fromMinutes(e.target.value) } : x)))} />
                  </td>
                  <td>
                    <select className="admin-context-select" value={l.asset} onChange={(e) => set('levels', v.levels.map((x, j) => (j === i ? { ...x, asset: e.target.value } : x)))}>
                      {vocab.assets.map((a) => (
                        <option key={a}>{a}</option>
                      ))}
                    </select>
                  </td>
                  <td>
                    <input className="admin-context-select" type="number" value={l.amount} onChange={(e) => set('levels', v.levels.map((x, j) => (j === i ? { ...x, amount: Number(e.target.value) || 0 } : x)))} />
                  </td>
                  <td>
                    <input
                      className="admin-context-select"
                      type="number"
                      placeholder="same"
                      value={l.amount_cohost ?? ''}
                      onChange={(e) => set('levels', v.levels.map((x, j) => (j === i ? { ...x, amount_cohost: e.target.value === '' ? null : Number(e.target.value) } : x)))}
                    />
                  </td>
                  <td>
                    <input className="admin-context-select" value={l.label || ''} onChange={(e) => set('levels', v.levels.map((x, j) => (j === i ? { ...x, label: e.target.value } : x)))} />
                  </td>
                  <td>
                    <Button size="sm" variant="ghost" onClick={() => set('levels', v.levels.filter((_, j) => j !== i))}>
                      Remove
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {v.reward_mode === 'fixed_levels' ? (
          <Button size="sm" variant="secondary" style={{ marginTop: 8 }} onClick={() => set('levels', [...v.levels, { threshold_ms: (v.levels.at(-1)?.threshold_ms || 0) + 30 * MIN, asset: 'coins', amount: 100, amount_cohost: null, label: '' }])}>
            Add level
          </Button>
        ) : null}
      </Card>

      <Card title="Limits">
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))', gap: 12 }}>
          <Field label="Max total per period (0 = none)" type="number" value={v.max_total} onChange={(e) => set('max_total', Number(e.target.value) || 0)} />
          <Field label="Max per day" type="number" value={v.max_per_day} onChange={(e) => set('max_per_day', Number(e.target.value) || 0)} />
          <Field label="Max per week" type="number" value={v.max_per_week} onChange={(e) => set('max_per_week', Number(e.target.value) || 0)} />
          <Field label="Max per month" type="number" value={v.max_per_month} onChange={(e) => set('max_per_month', Number(e.target.value) || 0)} />
          <Field label="Min gap between rewards (minutes)" type="number" value={minutes(v.min_interval_ms)} onChange={(e) => set('min_interval_ms', fromMinutes(e.target.value))} />
          <Field label="Condition grace after period end (minutes)" type="number" value={minutes(v.qualification_extension_ms)} onChange={(e) => set('qualification_extension_ms', fromMinutes(e.target.value))} hint="Blocked thresholds get this long to satisfy conditions before expiring." />
        </div>
      </Card>

      <Card title="Conditions (optional)">
        <ConditionEditor vocab={vocab} value={(v.conditions as CondNode) || {}} onChange={(c) => set('conditions', c)} />
      </Card>

      <Card title="Delivery and notifications">
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))', gap: 12 }}>
          <Select label="Delivery" value={v.delivery} options={vocab.deliveries} onChange={(x) => set('delivery', x)} hint="direct = added to balance the second it is earned; claim = host taps Claim" />
          {v.delivery === 'claim' ? (
            <>
              <Select label="Claim window" value={v.claim_rule} options={vocab.claim_rules} onChange={(x) => set('claim_rule', x)} />
              {v.claim_rule === 'relative' ? <Field label="Claimable after (minutes)" type="number" value={minutes(v.claim_after_ms)} onChange={(e) => set('claim_after_ms', fromMinutes(e.target.value))} /> : null}
              {v.claim_rule === 'calendar_days' ? (
                <Field
                  label="Days of month (comma-separated)"
                  value={v.claim_days_of_month.join(',')}
                  onChange={(e) =>
                    set(
                      'claim_days_of_month',
                      e.target.value
                        .split(',')
                        .map((s) => Number(s.trim()))
                        .filter((n) => n >= 1 && n <= 31),
                    )
                  }
                />
              ) : null}
              {v.claim_rule === 'fixed_dates' ? (
                <>
                  <Field label="Claim from" type="datetime-local" value={v.claim_from ? v.claim_from.slice(0, 16) : ''} onChange={(e) => set('claim_from', e.target.value ? new Date(e.target.value).toISOString() : null)} />
                  <Field label="Claim until" type="datetime-local" value={v.claim_until ? v.claim_until.slice(0, 16) : ''} onChange={(e) => set('claim_until', e.target.value ? new Date(e.target.value).toISOString() : null)} />
                </>
              ) : null}
              <Field label="Expires after (minutes, 0 = never)" type="number" value={minutes(v.claim_expires_ms)} onChange={(e) => set('claim_expires_ms', fromMinutes(e.target.value))} />
              <Field label="Max claims per day (0 = none)" type="number" value={v.claim_max_per_day} onChange={(e) => set('claim_max_per_day', Number(e.target.value) || 0)} />
            </>
          ) : null}
        </div>
        <div style={{ display: 'flex', gap: 16, marginTop: 10, flexWrap: 'wrap' }}>
          <label style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
            <input type="checkbox" checked={v.notify_push} onChange={(e) => set('notify_push', e.target.checked)} /> Push
          </label>
          <label style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
            <input type="checkbox" checked={v.notify_notice} onChange={(e) => set('notify_notice', e.target.checked)} /> Inbox notice
          </label>
          <label style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
            <input type="checkbox" checked={v.notify_live_toast} onChange={(e) => set('notify_live_toast', e.target.checked)} /> In-live toast
          </label>
        </div>
        <TextArea label="Note (shown in the version list)" value={v.note} onChange={(e) => set('note', e.target.value)} style={{ marginTop: 10 }} />
      </Card>

      <Card title="Simulate">
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))', gap: 12 }}>
          <Select label="Role" value={roleName(sim.role)} options={vocab.roles.map((r) => r.name)} onChange={(x) => setSim({ ...sim, role: vocab.roles.find((r) => r.name === x)?.id || 1 })} />
          <Field label="Audio minutes" type="number" value={minutes(sim.audio_ms)} onChange={(e) => setSim({ ...sim, audio_ms: fromMinutes(e.target.value) })} />
          <Field label="Video minutes" type="number" value={minutes(sim.video_ms)} onChange={(e) => setSim({ ...sim, video_ms: fromMinutes(e.target.value) })} />
          <Field label="Best session minutes" type="number" value={minutes(sim.session_ms)} onChange={(e) => setSim({ ...sim, session_ms: fromMinutes(e.target.value) })} />
          <Field label="Already paid up to (minutes)" type="number" value={minutes(sim.already_paid_ms)} onChange={(e) => setSim({ ...sim, already_paid_ms: fromMinutes(e.target.value) })} />
        </div>
        {simOut ? <pre style={{ fontSize: 12, marginTop: 10 }}>{JSON.stringify(simOut, null, 2)}</pre> : null}
      </Card>

      <div style={{ display: 'flex', gap: 8, margin: '12px 0 32px' }}>
        <Button variant="secondary" disabled={busy} onClick={() => void validate()}>
          Validate & simulate
        </Button>
        <Button disabled={busy} onClick={() => void save()}>
          Save draft
        </Button>
      </div>
    </div>
  )
}

function Select({ label, value, options, onChange, hint }: { label: string; value: string; options: string[]; onChange: (v: string) => void; hint?: string }) {
  return (
    <label style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
      <span className="muted" style={{ fontSize: 11 }}>
        {label}
      </span>
      <select className="admin-context-select" value={value} onChange={(e) => onChange(e.target.value)}>
        {options.map((o) => (
          <option key={o} value={o}>
            {o}
          </option>
        ))}
      </select>
      {hint ? (
        <span className="muted" style={{ fontSize: 11 }}>
          {hint}
        </span>
      ) : null}
    </label>
  )
}

// ─── condition tree editor ───────────────────────────────────────────────────

function ConditionEditor({ vocab, value, onChange }: { vocab: Vocab; value: CondNode; onChange: (c: CondNode) => void }) {
  const empty = !isGroup(value) && !('type' in value)
  if (empty) {
    return (
      <div>
        <p className="muted" style={{ fontSize: 12 }}>
          No conditions: time alone earns the reward.
        </p>
        <Button size="sm" variant="secondary" onClick={() => onChange({ all: [] })}>
          Add conditions
        </Button>
      </div>
    )
  }
  return (
    <div>
      <NodeEditor vocab={vocab} node={value} onChange={onChange} depth={1} onRemove={() => onChange({})} />
    </div>
  )
}

function NodeEditor({ vocab, node, onChange, depth, onRemove }: { vocab: Vocab; node: CondNode; onChange: (n: CondNode) => void; depth: number; onRemove: () => void }) {
  if (isGroup(node)) {
    const key: 'all' | 'any' = 'all' in node ? 'all' : 'any'
    const children = node[key] || []
    const setChildren = (c: CondNode[]) => onChange({ [key]: c } as CondGroup)
    return (
      <div style={{ border: '1px solid var(--line)', borderRadius: 'var(--radius-sm)', padding: 10, marginTop: 6 }}>
        <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
          <select className="admin-context-select" value={key} onChange={(e) => onChange({ [e.target.value]: children } as CondGroup)}>
            <option value="all">ALL of</option>
            <option value="any">ANY of</option>
          </select>
          <span style={{ flex: 1 }} />
          <Button size="sm" variant="ghost" onClick={() => setChildren([...children, { type: vocab.conditions[0].type, op: vocab.conditions[0].ops[0], window: 'period', value: 1 }])}>
            + condition
          </Button>
          {depth < vocab.condition_limits.depth ? (
            <Button size="sm" variant="ghost" onClick={() => setChildren([...children, { all: [] }])}>
              + group
            </Button>
          ) : null}
          <Button size="sm" variant="ghost" onClick={onRemove}>
            Remove
          </Button>
        </div>
        {children.map((c, i) => (
          <NodeEditor key={i} vocab={vocab} node={c} depth={depth + 1} onChange={(n) => setChildren(children.map((x, j) => (j === i ? n : x)))} onRemove={() => setChildren(children.filter((_, j) => j !== i))} />
        ))}
      </div>
    )
  }
  const spec = vocab.conditions.find((c) => c.type === node.type) || vocab.conditions[0]
  const leaf = node as CondLeaf
  return (
    <div style={{ display: 'flex', gap: 6, alignItems: 'center', flexWrap: 'wrap', marginTop: 6 }}>
      <select
        className="admin-context-select"
        value={leaf.type}
        onChange={(e) => {
          const s = vocab.conditions.find((c) => c.type === e.target.value)!
          onChange({ type: s.type, op: s.ops[0], window: s.windows[0], value: s.numeric ? 1 : [] })
        }}
      >
        {vocab.conditions.map((c) => (
          <option key={c.type} value={c.type}>
            {c.type}
          </option>
        ))}
      </select>
      <select className="admin-context-select" value={leaf.op} onChange={(e) => onChange({ ...leaf, op: e.target.value })}>
        {spec.ops.map((o) => (
          <option key={o}>{o}</option>
        ))}
      </select>
      {spec.numeric ? (
        <input className="admin-context-select" type="number" value={Number(leaf.value) || 0} onChange={(e) => onChange({ ...leaf, value: Number(e.target.value) || 0 })} />
      ) : (
        <input className="admin-context-select" placeholder="comma-separated values" value={Array.isArray(leaf.value) ? (leaf.value as string[]).join(',') : String(leaf.value ?? '')} onChange={(e) => onChange({ ...leaf, value: e.target.value.split(',').map((s) => s.trim()).filter(Boolean) })} />
      )}
      {spec.windows.length > 1 ? (
        <select className="admin-context-select" value={leaf.window || spec.windows[0]} onChange={(e) => onChange({ ...leaf, window: e.target.value })}>
          {spec.windows.map((w) => (
            <option key={w}>{w}</option>
          ))}
        </select>
      ) : null}
      {leaf.window === 'rolling_hours' || leaf.window === 'rolling_days' ? (
        <input className="admin-context-select" type="number" placeholder="n" style={{ width: 70 }} value={leaf.window_n || 0} onChange={(e) => onChange({ ...leaf, window_n: Number(e.target.value) || 0 })} />
      ) : null}
      <Button size="sm" variant="ghost" onClick={onRemove}>
        ×
      </Button>
    </div>
  )
}
