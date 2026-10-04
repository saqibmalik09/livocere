import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, Route, Routes, useNavigate, useParams } from 'react-router-dom'
import { del, get, patch, post } from '../lib/api'
import { ROLE_STATUS, rolesApi, type RoleView } from '../lib/roles'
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

/** Platform roles (agent, VIP, …) for USER_ROLE conditions and for reading a policy aloud. */
type UserRole = { slug: string; title: string }
function useUserRoles(): UserRole[] {
  const [roles, setRoles] = useState<UserRole[]>([])
  useEffect(() => {
    void (async () => {
      const r = await rolesApi.list(false)
      if (!r.ok) return
      setRoles(
        (r.data.items || [])
          .filter((x: RoleView) => x.status === ROLE_STATUS.active || x.status === ROLE_STATUS.draft)
          .map((x: RoleView) => ({ slug: x.slug, title: x.title || x.name || x.slug })),
      )
    })()
  }, [])
  return roles
}

// ─── plain-words policy ──────────────────────────────────────────────────────

const list = (xs: string[], conj = 'and') => (xs.length <= 1 ? xs.join('') : `${xs.slice(0, -1).join(', ')} ${conj} ${xs[xs.length - 1]}`)
const mins = (ms: number) => fmtMs(ms, { seconds: false })

const MODE_WORDS: Record<string, string> = {
  audio: 'audio live only',
  video: 'video live only',
  combined: 'audio or video live (both kinds of time added together)',
  either: 'audio or video live (whichever kind of time reaches the target first)',
  each: 'audio and video live (both kinds of time must each reach the target)',
}
const PERIOD_WORDS: Record<string, (v: Version) => string> = {
  session: () => 'within one single live session',
  day: () => 'accumulated across the business day (resets at the Live Time day start)',
  week: () => 'accumulated across the business week',
  month: () => 'accumulated across the business month',
  lifetime: () => 'accumulated over the whole account lifetime',
  rolling_days: (v) => `accumulated over any rolling ${v.rolling_days}-day window`,
}
const WINDOW_WORDS: Record<string, (n?: number) => string> = {
  period: () => 'in the reward period',
  current_day: () => 'in the current business day',
  calendar_week: () => 'in the calendar week',
  calendar_month: () => 'in the calendar month',
  lifetime: () => 'over the account lifetime',
  rolling_hours: (n) => `in the last ${n || 0} hours`,
  rolling_days: (n) => `in the last ${n || 0} days`,
}
const COND_WORDS: Record<string, { what: string; unit?: (n: number) => string }> = {
  SESSION_TIME: { what: 'a single live session', unit: (n) => `of at least ${mins(n)}` },
  LIVE_ROLE: { what: 'live role' },
  LIVE_MODE: { what: 'live mode' },
  USER_ROLE: { what: 'platform role' },
  ACCOUNT_AGE: { what: 'account age', unit: (n) => `${n} days` },
  RECEIVED_GIFT_VALUE: { what: 'gift coins received', unit: (n) => `${n} coins` },
  RECEIVED_GIFT_COUNT: { what: 'gifts received', unit: (n) => `${n} gifts` },
  UNIQUE_GIFTERS: { what: 'different gifters', unit: (n) => `${n} people` },
  SENT_GIFT_VALUE: { what: 'gift coins sent', unit: (n) => `${n} coins` },
  SENT_GIFT_COUNT: { what: 'gifts sent', unit: (n) => `${n} gifts` },
  UNIQUE_RECIPIENTS: { what: 'different people gifted', unit: (n) => `${n} people` },
  QUALIFIED_DAYS: { what: 'days that reached the time target', unit: (n) => `${n} days` },
}
const OP_WORDS: Record<string, string> = { gte: 'at least', lte: 'at most', eq: 'exactly', in: 'one of' }

function condWords(node: CondNode, userRoles: UserRole[], depth = 0): string {
  if (isGroup(node)) {
    const key: 'all' | 'any' = 'all' in node ? 'all' : 'any'
    const kids = (node[key] || []).map((k) => condWords(k, userRoles, depth + 1)).filter(Boolean)
    if (kids.length === 0) return ''
    if (kids.length === 1) return kids[0]
    const joined = list(kids, key === 'all' ? 'and' : 'or')
    return depth > 0 ? `(${joined})` : joined
  }
  const leaf = node as CondLeaf
  const w = COND_WORDS[leaf.type] || { what: leaf.type }
  const win = leaf.window && leaf.window !== 'period' ? ' ' + (WINDOW_WORDS[leaf.window] || (() => leaf.window))(leaf.window_n) : ''
  if (leaf.type === 'LIVE_ROLE') {
    const vals = (Array.isArray(leaf.value) ? (leaf.value as string[]) : [String(leaf.value ?? '')]).map((x) => (x === 'cohost' ? 'co-host' : x))
    return `the user is live as ${list(vals, 'or')}`
  }
  if (leaf.type === 'LIVE_MODE') {
    const vals = Array.isArray(leaf.value) ? (leaf.value as string[]) : [String(leaf.value ?? '')]
    return `the live is ${list(vals, 'or')}`
  }
  if (leaf.type === 'USER_ROLE') {
    const vals = (Array.isArray(leaf.value) ? (leaf.value as string[]) : [String(leaf.value ?? '')]).map((s) => userRoles.find((r) => r.slug === s)?.title || s)
    return `the user holds the platform role ${list(vals, 'or')}`
  }
  const n = Number(leaf.value) || 0
  if (leaf.type === 'SESSION_TIME') return `one live session lasts at least ${mins(n)}`
  if (leaf.type === 'ACCOUNT_AGE') return `the account is ${OP_WORDS[leaf.op] || leaf.op} ${n} days old`
  return `${w.what} ${OP_WORDS[leaf.op] || leaf.op} ${w.unit ? w.unit(n) : n}${win}`
}

/** The rule as a manager reads it: who, doing what, for how long, gets what, how, with which limits. */
function describePolicy(v: Version, vocab: Vocab | null, userRoles: UserRole[]): { verdict: string; lines: string[] } {
  const roleWord = (id: number) => (id === 2 ? 'co-host' : id === 1 ? 'host' : vocab?.roles.find((r) => r.id === id)?.name || String(id))
  const who = list(v.eligible_roles.map(roleWord), 'or')
  const mode = MODE_WORDS[v.mode_rule] || v.mode_rule
  const period = (PERIOD_WORDS[v.period_kind] || (() => v.period_kind))(v)
  const timeReq =
    v.time_requirement === 'single_session'
      ? 'in one unbroken session'
      : v.time_requirement === 'accumulated_with_min_session'
        ? `counting only sessions of at least ${mins(v.min_session_ms)}`
        : ''
  const hist = v.include_historical ? ' Time backfilled from before the rule went live counts too.' : ''

  const cohostNote = (host: number, co: number | null | undefined) => (co != null && co !== host ? ` (co-host ${co})` : '')
  const reward =
    v.reward_mode === 'repeating'
      ? `${v.repeat_amount} ${v.repeat_asset}${cohostNote(v.repeat_amount, v.repeat_amount_cohost)} every ${mins(v.repeat_interval_ms)} of live time`
      : list(
          [...v.levels].sort((a, b) => a.threshold_ms - b.threshold_ms).map((l) => `${l.amount} ${l.asset}${cohostNote(l.amount, l.amount_cohost)} at ${mins(l.threshold_ms)}${l.label ? ` (${l.label})` : ''}`),
          'and',
        )

  const limits: string[] = []
  if (v.max_total) limits.push(`at most ${v.max_total} reward${v.max_total === 1 ? '' : 's'} per ${v.period_kind === 'rolling_days' ? 'window' : v.period_kind}`)
  if (v.max_per_day) limits.push(`at most ${v.max_per_day} per day`)
  if (v.max_per_week) limits.push(`at most ${v.max_per_week} per week`)
  if (v.max_per_month) limits.push(`at most ${v.max_per_month} per month`)
  if (v.min_interval_ms) limits.push(`at least ${mins(v.min_interval_ms)} between two rewards`)

  const cond = condWords((v.conditions as CondNode) || {}, userRoles)
  const grace = v.qualification_extension_ms ? ` A reward blocked only by a condition gets ${mins(v.qualification_extension_ms)} after the period ends to satisfy it.` : ''

  let delivery: string
  if (v.delivery === 'direct') delivery = 'added to the balance the moment the time is reached'
  else {
    const open =
      v.claim_rule === 'relative'
        ? `${mins(v.claim_after_ms)} after it is earned`
        : v.claim_rule === 'calendar_days'
          ? `on day${v.claim_days_of_month.length === 1 ? '' : 's'} ${list(v.claim_days_of_month.map(String), 'and')} of each month`
          : v.claim_rule === 'fixed_dates'
            ? `from ${v.claim_from ? fmtClock(v.claim_from) : '—'}${v.claim_until ? ` until ${fmtClock(v.claim_until)}` : ''}`
            : 'immediately'
    delivery = `held until the host taps Claim; the claim window opens ${open}${v.claim_expires_ms ? ` and closes ${mins(v.claim_expires_ms)} later` : ''}${v.claim_max_per_day ? `; at most ${v.claim_max_per_day} claim${v.claim_max_per_day === 1 ? '' : 's'} a day` : ''}`
  }
  const notify = [v.notify_push ? 'push' : '', v.notify_notice ? 'inbox notice' : '', v.notify_live_toast ? 'in-live toast' : ''].filter(Boolean)

  const verdict =
    `Policy: a ${who} who goes live in ${mode}${timeReq ? `, ${timeReq}` : ''}, ${period}, ` +
    `earns ${reward}${cond ? `, provided ${cond}` : ''}. The reward is ${delivery}.` +
    (limits.length ? ` Limits: ${list(limits)}.` : '') +
    hist +
    grace

  const lines = [
    `Who: ${who}.`,
    `Live kind: ${mode}.`,
    `Time: ${period}${timeReq ? `, ${timeReq}` : ''}.${hist}`,
    `Reward: ${reward}.`,
    cond ? `Conditions: only if ${cond}.${grace}` : 'Conditions: none — time alone earns it.',
    limits.length ? `Limits: ${list(limits)}.` : 'Limits: none.',
    `Delivery: ${delivery}.`,
    `Tells the host by: ${notify.length ? list(notify) : 'nothing (silent)'}.`,
    `When this version is activated over a running one: ${
      v.change_behavior === 'immediate' ? 'applies at once to periods already in progress' : v.change_behavior === 'new_sessions' ? 'applies from the next live session' : 'applies from the next day/week/month period; periods already started keep the old rule'
    }.`,
  ]
  return { verdict, lines }
}

function PolicyText({ v, vocab, userRoles, compact }: { v: Version; vocab: Vocab | null; userRoles: UserRole[]; compact?: boolean }) {
  const { verdict, lines } = useMemo(() => describePolicy(v, vocab, userRoles), [v, vocab, userRoles])
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText([verdict, '', ...lines].join('\n'))
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1500)
    } catch {
      /* clipboard unavailable: text is still on screen */
    }
  }
  return (
    <div style={{ fontSize: compact ? 12 : 13, lineHeight: 1.5 }}>
      <p style={{ margin: '0 0 8px', fontWeight: 600 }}>{verdict}</p>
      {!compact ? (
        <ul style={{ margin: 0, paddingLeft: 18 }}>
          {lines.map((l, i) => (
            <li key={i}>{l}</li>
          ))}
        </ul>
      ) : null}
      <div style={{ marginTop: 8 }}>
        <Button size="sm" variant="ghost" onClick={() => void copy()}>
          {copied ? 'Copied' : 'Copy text'}
        </Button>
      </div>
    </div>
  )
}

type SimOut = { verified_ms: number; thresholds_reached: number[] | null; amounts: { threshold_ms: number; asset: string; amount: number }[] | null; next_threshold_ms: number; reason?: string }

/** What the simulation means, under the raw JSON. */
function simWords(v: Version, sim: { role: number; audio_ms: number; video_ms: number; session_ms: number; already_paid_ms: number }, out: SimOut): string {
  const role = sim.role === 2 ? 'co-host' : 'host'
  const input = v.time_requirement === 'single_session' ? `one session of ${mins(sim.session_ms)}` : `${mins(sim.audio_ms)} audio + ${mins(sim.video_ms)} video`
  if (out.reason === 'ROLE_NOT_ALLOWED') return `A ${role} is not eligible under this rule: nothing is paid.`
  if (out.reason) return `Not paid: ${out.reason}.`
  const paid = (out.amounts || []).map((a) => `${a.amount} ${a.asset} at ${mins(a.threshold_ms)}`)
  const already = sim.already_paid_ms ? ` (levels up to ${mins(sim.already_paid_ms)} already paid earlier in the period)` : ''
  const next = out.next_threshold_ms > 0 ? ` Next reward at ${mins(out.next_threshold_ms)} — ${mins(Math.max(0, out.next_threshold_ms - out.verified_ms))} more live time.` : ' No further level in this period.'
  if (paid.length === 0) return `A ${role} with ${input} counts as ${mins(out.verified_ms)} verified${already}: no new level reached.${next}`
  return `A ${role} with ${input} counts as ${mins(out.verified_ms)} verified${already} and receives ${list(paid)}.${next}`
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
  const vocab = useVocab()
  const userRoles = useUserRoles()
  const [c, setC] = useState<Campaign | null>(null)
  const [versions, setVersions] = useState<Version[]>([])
  const [error, setError] = useState('')
  const [msg, setMsg] = useState('')
  const [reading, setReading] = useState<string>('')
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
      {(() => {
        const active = versions.find((x) => x.status === 'active')
        return active ? (
          <Card title={`Policy now in force (v${active.version_no})`}>
            <PolicyText v={active} vocab={vocab} userRoles={userRoles} />
          </Card>
        ) : null
      })()}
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
                    <div style={{ marginTop: 4 }}>
                      <Button size="sm" variant="ghost" onClick={() => setReading(reading === v.id ? '' : v.id)}>
                        {reading === v.id ? 'Hide' : 'Read policy'}
                      </Button>
                    </div>
                  </td>
                  <td style={{ fontSize: 12 }}>
                    <RuleSummary v={v} />
                    {reading === v.id ? (
                      <div style={{ marginTop: 8, padding: 10, border: '1px solid var(--line)', borderRadius: 'var(--radius-sm)' }}>
                        <PolicyText v={v} vocab={vocab} userRoles={userRoles} />
                      </div>
                    ) : null}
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
  const userRoles = useUserRoles()
  const [v, setV] = useState<Version>(blank())
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [busy, setBusy] = useState(false)
  const [sim, setSim] = useState({ role: 1, audio_ms: 0, video_ms: 45 * MIN, session_ms: 45 * MIN, already_paid_ms: 0 })
  const [simOut, setSimOut] = useState<SimOut | null>(null)
  const [simFor, setSimFor] = useState<Version | null>(null)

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
    const r = await post<{ ok: boolean; normalized: Version; simulation?: SimOut }>(`/v1/admin/rewards/campaigns/${id}/versions/validate`, { ...payload, simulate: sim })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      setOk('')
      return
    }
    setError('')
    setOk('Valid. ' + (r.data.simulation ? 'Simulation below.' : ''))
    setSimOut(r.data.simulation || null)
    // Read the verdict from the server's normalized rule, not the half-typed form.
    setSimFor(r.data.normalized ? { ...v, ...r.data.normalized, levels: r.data.normalized.levels?.length ? r.data.normalized.levels : v.levels } : v)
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
        <ConditionEditor vocab={vocab} userRoles={userRoles} value={(v.conditions as CondNode) || {}} onChange={(c) => set('conditions', c)} />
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
        {simOut ? (
          <>
            <pre style={{ fontSize: 12, marginTop: 10 }}>{JSON.stringify(simOut, null, 2)}</pre>
            <div style={{ borderTop: '1px solid var(--line)', paddingTop: 10, marginTop: 4 }}>
              <div className="muted" style={{ fontSize: 11, marginBottom: 4 }}>
                What this means
              </div>
              <p style={{ margin: '0 0 10px', fontSize: 13 }}>{simWords(simFor || v, sim, simOut)}</p>
              <div className="muted" style={{ fontSize: 11, marginBottom: 4 }}>
                The rule that was applied
              </div>
              <PolicyText v={simFor || v} vocab={vocab} userRoles={userRoles} compact />
            </div>
          </>
        ) : null}
      </Card>

      <Card title="Policy in plain words">
        <p className="muted" style={{ fontSize: 12, marginTop: 0 }}>
          Updates as you edit. This is what managers and support read to know exactly who gets what, when, and how.
        </p>
        <PolicyText v={v} vocab={vocab} userRoles={userRoles} />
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

const COND_LABEL: Record<string, string> = {
  SESSION_TIME: 'Single session length',
  LIVE_ROLE: 'Live role (host / co-host)',
  LIVE_MODE: 'Live mode (audio / video)',
  USER_ROLE: 'User role (platform role)',
  ACCOUNT_AGE: 'Account age (days)',
  RECEIVED_GIFT_VALUE: 'Gift coins received',
  RECEIVED_GIFT_COUNT: 'Gifts received',
  UNIQUE_GIFTERS: 'Different gifters',
  SENT_GIFT_VALUE: 'Gift coins sent',
  SENT_GIFT_COUNT: 'Gifts sent',
  UNIQUE_RECIPIENTS: 'Different people gifted',
  QUALIFIED_DAYS: 'Days that reached the target',
}

/** Values a set-valued condition can take: the real roles/modes, never free text. */
function suggestionsFor(type: string, vocab: Vocab, userRoles: UserRole[]): { value: string; label: string }[] | null {
  switch (type) {
    case 'LIVE_ROLE':
      return vocab.roles.map((r) => ({ value: r.name, label: r.name === 'cohost' ? 'Co-host' : r.name === 'host' ? 'Host' : r.name }))
    case 'LIVE_MODE':
      return [
        { value: 'audio', label: 'Audio' },
        { value: 'video', label: 'Video' },
      ]
    case 'USER_ROLE':
      return userRoles.map((r) => ({ value: r.slug, label: r.title }))
    default:
      return null
  }
}

/** Multi-select as toggle chips (op `in`) or a single pick (op `eq`); extra slugs typed by hand stay selectable. */
function MultiPick({ options, value, single, onChange, placeholder }: { options: { value: string; label: string }[]; value: string[]; single: boolean; onChange: (v: string[]) => void; placeholder: string }) {
  const [custom, setCustom] = useState('')
  const known = new Set(options.map((o) => o.value))
  const extras = value.filter((x) => !known.has(x)).map((x) => ({ value: x, label: x }))
  const all = [...options, ...extras]
  if (single) {
    return (
      <select className="admin-context-select" value={value[0] || ''} onChange={(e) => onChange(e.target.value ? [e.target.value] : [])}>
        <option value="">{placeholder}</option>
        {all.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    )
  }
  return (
    <div style={{ display: 'flex', gap: 4, flexWrap: 'wrap', alignItems: 'center' }}>
      {all.length === 0 ? (
        <span className="muted" style={{ fontSize: 11 }}>
          {placeholder}
        </span>
      ) : null}
      {all.map((o) => {
        const on = value.includes(o.value)
        return (
          <button
            key={o.value}
            type="button"
            className="status-pill"
            onClick={() => onChange(on ? value.filter((x) => x !== o.value) : [...value, o.value])}
            style={{
              cursor: 'pointer',
              fontSize: 11,
              border: on ? '1px solid var(--accent, #2563eb)' : '1px solid var(--line)',
              background: on ? 'var(--accent-soft, rgba(37,99,235,.1))' : 'transparent',
              fontWeight: on ? 600 : 400,
            }}
            title={o.value}
          >
            {on ? '✓ ' : ''}
            {o.label}
          </button>
        )
      })}
      <input
        className="admin-context-select"
        style={{ width: 130 }}
        placeholder="other slug…"
        value={custom}
        onChange={(e) => setCustom(e.target.value)}
        onKeyDown={(e) => {
          if (e.key !== 'Enter') return
          e.preventDefault()
          const s = custom.trim()
          if (s && !value.includes(s)) onChange([...value, s])
          setCustom('')
        }}
      />
    </div>
  )
}

function ConditionEditor({ vocab, userRoles, value, onChange }: { vocab: Vocab; userRoles: UserRole[]; value: CondNode; onChange: (c: CondNode) => void }) {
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
      <NodeEditor vocab={vocab} userRoles={userRoles} node={value} onChange={onChange} depth={1} onRemove={() => onChange({})} />
      <p className="muted" style={{ fontSize: 11, marginTop: 8 }}>
        Reads as: {condWords(value, userRoles) || '—'}
      </p>
    </div>
  )
}

function NodeEditor({ vocab, userRoles, node, onChange, depth, onRemove }: { vocab: Vocab; userRoles: UserRole[]; node: CondNode; onChange: (n: CondNode) => void; depth: number; onRemove: () => void }) {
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
          <NodeEditor key={i} vocab={vocab} userRoles={userRoles} node={c} depth={depth + 1} onChange={(n) => setChildren(children.map((x, j) => (j === i ? n : x)))} onRemove={() => setChildren(children.filter((_, j) => j !== i))} />
        ))}
      </div>
    )
  }
  const spec = vocab.conditions.find((c) => c.type === node.type) || vocab.conditions[0]
  const leaf = node as CondLeaf
  const suggestions = suggestionsFor(leaf.type, vocab, userRoles)
  const values = Array.isArray(leaf.value) ? (leaf.value as string[]) : leaf.value != null && leaf.value !== '' ? [String(leaf.value)] : []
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
            {COND_LABEL[c.type] || c.type}
          </option>
        ))}
      </select>
      <select className="admin-context-select" value={leaf.op} onChange={(e) => onChange({ ...leaf, op: e.target.value, value: e.target.value === 'eq' && Array.isArray(leaf.value) ? (leaf.value as string[]).slice(0, 1) : leaf.value })}>
        {spec.ops.map((o) => (
          <option key={o} value={o}>
            {OP_WORDS[o] || o}
          </option>
        ))}
      </select>
      {spec.numeric ? (
        <input className="admin-context-select" type="number" value={Number(leaf.value) || 0} onChange={(e) => onChange({ ...leaf, value: Number(e.target.value) || 0 })} />
      ) : suggestions ? (
        <MultiPick
          options={suggestions}
          value={values}
          single={leaf.op === 'eq'}
          onChange={(vals) => onChange({ ...leaf, value: vals })}
          placeholder={leaf.type === 'USER_ROLE' ? (userRoles.length ? 'pick roles' : 'loading roles…') : 'pick'}
        />
      ) : (
        <input className="admin-context-select" placeholder="comma-separated values" value={values.join(',')} onChange={(e) => onChange({ ...leaf, value: e.target.value.split(',').map((s) => s.trim()).filter(Boolean) })} />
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
