import { useCallback, useEffect, useMemo, useState, type CSSProperties } from 'react'
import { Link } from 'react-router-dom'
import { del, get, post, put } from '../lib/api'
import { rolesApi, type RoleView } from '../lib/roles'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

/**
 * Paid chat & calls. A sender can be charged for messaging or calling a
 * receiver: per message or per conversation, per call or per minute. Prices
 * come from the role-to-role rules below or, when allowed here, from the
 * receiver's own price card. Free roles, the promotional allowance, the
 * platform fee, payout mode (direct / claim) and notifications are all in
 * the control panel, which renders from the schema the server returns.
 */

type ControlKind = 'bool' | 'int' | 'string' | 'enum' | 'roles' | 'datetime' | 'username'

type Control = {
  name: string
  kind: ControlKind
  group: string
  label: string
  help: string
  min?: number
  max?: number
  options?: string[]
}

type Values = Record<string, boolean | number | string>

type SettingsPayload = { values: Values; controls: Control[] }

type ChannelRates = {
  message_price: number
  message_unit: 'message' | 'conversation'
  audio_price: number
  audio_unit: 'call' | 'minute'
  video_price: number
  video_unit: 'call' | 'minute'
}

type Rate = ChannelRates & {
  id: string
  label: string
  enabled: boolean
  from_role_ids: number[]
  to_role_ids: number[]
  priority: number
  archived_at?: string
}

type RateDraft = Omit<Rate, 'id'> & { id?: string }

type Charge = {
  id: string
  channel: 'message' | 'audio' | 'video'
  unit: string
  conversation_id: string
  call_id: string
  message_id: string
  minute: number
  payer_id: string
  earner_id: string
  debit_currency: string
  credit_currency: string
  amount: number
  fee: number
  net: number
  promo: boolean
  status: 'paid' | 'claimable' | 'claimed' | 'expired'
  created_at: string
  expires_at?: string
  claimed_at?: string
}

type UserRate = ChannelRates & { user_id: string; username: string; full_name: string; updated_at: string }

const GROUPS: { key: string; title: string; blurb: string }[] = [
  { key: 'general', title: 'General & fee', blurb: 'Master switch, currencies and the platform fee.' },
  { key: 'free', title: 'Free roles', blurb: 'Roles that are never charged, whatever a rule or a user sets.' },
  { key: 'user', title: 'User-set rates', blurb: 'Let chosen roles price their own messages and calls.' },
  { key: 'payout', title: 'Payout', blurb: 'Direct credit or claim, and how long claims stay open.' },
  { key: 'promo', title: 'Promotion', blurb: 'Free messages and call minutes per payer per period, with an optional window.' },
  { key: 'notify', title: 'Notifications', blurb: 'What the sender and receiver see when a charge happens.' },
]

const selectStyle: CSSProperties = {
  height: 36,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 10px',
  background: 'var(--surface)',
  fontSize: 13,
  width: '100%',
}

const labelStyle: CSSProperties = { display: 'flex', flexDirection: 'column', gap: 6 }
const titleStyle: CSSProperties = { fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }

const fmt = new Intl.NumberFormat('en-US')
const emptyRate = (): RateDraft => ({
  label: '',
  enabled: true,
  from_role_ids: [],
  to_role_ids: [],
  priority: 0,
  message_price: 0,
  message_unit: 'message',
  audio_price: 0,
  audio_unit: 'minute',
  video_price: 0,
  video_unit: 'minute',
})

export function SettingsPaidContactPage() {
  const [controls, setControls] = useState<Control[]>([])
  const [values, setValues] = useState<Values>({})
  const [rates, setRates] = useState<Rate[]>([])
  const [roles, setRoles] = useState<RoleView[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [draft, setDraft] = useState<RateDraft | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    const [s, r, rr] = await Promise.all([
      get<SettingsPayload>('/v1/admin/settings/paid-contact'),
      get<{ rates: Rate[] }>('/v1/admin/paid-contact/rates'),
      rolesApi.list(),
    ])
    setLoading(false)
    if (!s.ok) {
      setError(s.message)
      return
    }
    setError('')
    setControls(s.data.controls || [])
    setValues(s.data.values || {})
    if (r.ok) setRates(r.data.rates || [])
    if (rr.ok) setRoles((rr.data.items || []).filter((x) => x.status === 2))
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const set = (name: string, v: boolean | number | string) => {
    setValues((old) => ({ ...old, [name]: v }))
    setOk('')
  }

  const save = async () => {
    setSaving(true)
    setError('')
    setOk('')
    const body: Values = {}
    for (const c of controls) {
      const v = values[c.name]
      if (v === undefined) continue
      body[c.name] = c.kind === 'int' ? Math.floor(Number(v) || 0) : v
    }
    const r = await put<SettingsPayload>('/v1/admin/settings/paid-contact', body)
    setSaving(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setValues(r.data.values || {})
    setOk('Saved. Changes apply to the next message or call.')
  }

  const archive = async (rate: Rate) => {
    if (!window.confirm(`Archive "${rate.label}"? It stops applying immediately; past charges stay in history.`)) return
    const r = await del<{ archived: boolean }>(`/v1/admin/paid-contact/rates/${rate.id}`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(`"${rate.label}" archived.`)
    void load()
  }

  const roleName = (id: number) => roles.find((r) => r.id === id)?.title || `#${id}`
  const roleList = (ids: number[]) => (ids.length ? ids.map(roleName).join(', ') : 'Anyone')
  const enabled = Boolean(values.enabled)

  if (loading) {
    return (
      <div className="withdraw-page">
        <PageLoader label="Loading paid chat & calls…" />
      </div>
    )
  }

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Paid chat &amp; calls</h1>
          <p>
            Charge senders for messaging or calling people. Set who pays whom with role rules, or let chosen roles
            price themselves. Earnings land in the receiver's wallet directly or wait to be claimed, and count toward
            Role commission programs that use this source.
          </p>
        </div>
        <Button loading={saving} onClick={() => void save()}>
          Save settings
        </Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      {!enabled ? (
        <div className="ok-banner" style={{ background: 'var(--surface-2, #f8fafc)' }}>
          The feature is <b>off</b>: nothing is charged and nothing is shown in the app. Turn on "Paid chat &amp; calls
          enabled" below and save to start.
        </div>
      ) : null}

      {GROUPS.map((g) => {
        const items = controls.filter((c) => c.group === g.key)
        if (!items.length) return null
        return (
          <Card key={g.key} title={g.title}>
            <p className="muted" style={{ marginTop: -8, marginBottom: 14, fontSize: 13 }}>
              {g.blurb}
            </p>
            <div className="form-grid">
              {items.map((c) => (
                <ControlField key={c.name} control={c} value={values[c.name]} roles={roles} onChange={(v) => set(c.name, v)} />
              ))}
            </div>
          </Card>
        )
      })}
      <div className="form-actions">
        <Button loading={saving} onClick={() => void save()}>
          Save settings
        </Button>
      </div>

      {draft ? (
        <RateEditor
          draft={draft}
          roles={roles}
          onClose={() => setDraft(null)}
          onSaved={(msg) => {
            setDraft(null)
            setOk(msg)
            void load()
          }}
          onError={setError}
        />
      ) : null}

      <Card
        title="Rate rules (who pays whom)"
        actions={
          <Button onClick={() => setDraft(emptyRate())} disabled={!!draft}>
            New rule
          </Button>
        }
      >
        <p className="muted" style={{ marginTop: -8, marginBottom: 14, fontSize: 13 }}>
          The first enabled rule whose "from" roles include the sender and whose "to" roles include the receiver sets the
          price (highest priority first). Empty role lists mean anyone. A receiver's own card, when allowed, replaces the
          rule; a sender in a free role is never charged.
        </p>
        {rates.length === 0 ? (
          <p className="muted">No rules yet. Without a rule (or user-set rates) every message and call is free.</p>
        ) : (
          <table className="data-table" style={{ width: '100%' }}>
            <thead>
              <tr>
                <th>Rule</th>
                <th>From (sender)</th>
                <th>To (receiver)</th>
                <th>Message</th>
                <th>Audio</th>
                <th>Video</th>
                <th>Priority</th>
                <th>Status</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rates.map((r) => (
                <tr key={r.id}>
                  <td style={{ fontWeight: 600 }}>{r.label}</td>
                  <td>{roleList(r.from_role_ids)}</td>
                  <td>{roleList(r.to_role_ids)}</td>
                  <td className="nowrap">{priceText(r.message_price, r.message_unit, values.debit_currency)}</td>
                  <td className="nowrap">{priceText(r.audio_price, r.audio_unit, values.debit_currency)}</td>
                  <td className="nowrap">{priceText(r.video_price, r.video_unit, values.debit_currency)}</td>
                  <td>{r.priority}</td>
                  <td>
                    <span className={`chip${r.enabled ? ' is-active' : ''}`}>{r.enabled ? 'Enabled' : 'Off'}</span>
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    <Button variant="ghost" onClick={() => setDraft({ ...r })}>
                      Edit
                    </Button>{' '}
                    <Button variant="ghost" onClick={() => void archive(r)}>
                      Archive
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>

      <UserRatesCard currency={String(values.debit_currency || '')} />
      <ChargesCard />
    </div>
  )
}

function priceText(amount: number, unit: string, currency: unknown) {
  if (!amount) return <span className="muted">free</span>
  return `${fmt.format(amount)} ${String(currency || '')} / ${unit}`
}

// ─── control panel fields ────────────────────────────────────────────────────

function ControlField({
  control: c,
  value,
  roles,
  onChange,
}: {
  control: Control
  value: boolean | number | string | undefined
  roles: RoleView[]
  onChange: (v: boolean | number | string) => void
}) {
  if (c.kind === 'roles') {
    return <RolePicker label={c.label} help={c.help} value={String(value ?? '')} roles={roles} onChange={onChange} />
  }
  if (c.kind === 'bool') {
    return (
      <label style={labelStyle}>
        <span style={titleStyle}>{c.label}</span>
        <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
          <input type="checkbox" checked={Boolean(value)} onChange={(e) => onChange(e.target.checked)} />
          <span style={{ fontSize: 13 }}>{value ? 'On' : 'Off'}</span>
        </label>
        <span className="muted" style={{ fontSize: 12 }}>
          {c.help}
        </span>
      </label>
    )
  }
  if (c.kind === 'enum') {
    return (
      <label style={labelStyle}>
        <span style={titleStyle}>{c.label}</span>
        <select style={selectStyle} value={String(value ?? '')} onChange={(e) => onChange(e.target.value)}>
          {(c.options || []).map((o) => (
            <option key={o} value={o}>
              {o}
            </option>
          ))}
        </select>
        <span className="muted" style={{ fontSize: 12 }}>
          {c.help}
        </span>
      </label>
    )
  }
  if (c.kind === 'int') {
    return (
      <Field
        label={c.label}
        hint={c.help}
        type="number"
        min={c.min}
        max={c.max}
        value={String(value ?? 0)}
        onChange={(e) => onChange(Math.floor(Number(e.target.value) || 0))}
      />
    )
  }
  if (c.kind === 'datetime') {
    return (
      <Field
        label={c.label}
        hint={`${c.help} Your local time; stored as UTC.`}
        type="datetime-local"
        value={toLocalInput(String(value ?? ''))}
        onChange={(e) => onChange(fromLocalInput(e.target.value))}
      />
    )
  }
  return (
    <Field
      label={c.label}
      hint={c.help}
      value={String(value ?? '')}
      placeholder={c.kind === 'username' ? 'username (without @)' : undefined}
      onChange={(e) => onChange(e.target.value)}
      maxLength={200}
    />
  )
}

/** RFC 3339 (UTC) → the browser's datetime-local value in local time. */
function toLocalInput(iso: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** datetime-local (local time) → RFC 3339 UTC, or '' when cleared. */
function fromLocalInput(v: string): string {
  if (!v) return ''
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return ''
  return d.toISOString().replace(/\.\d{3}Z$/, 'Z')
}

function RolePicker({
  label,
  help,
  value,
  roles,
  onChange,
}: {
  label: string
  help: string
  value: string
  roles: RoleView[]
  onChange: (v: string) => void
}) {
  const selected = useMemo(
    () =>
      new Set(
        value
          .split(',')
          .map((s) => Number(s.trim()))
          .filter((n) => n > 0),
      ),
    [value],
  )
  const ids = useMemo(() => [...selected], [selected])
  return (
    <RoleChips
      label={label}
      help={`${help} Stored as: ${value || '(none)'}`}
      value={ids}
      roles={roles}
      onChange={(v) => onChange([...v].sort((a, b) => a - b).join(','))}
    />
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
  const selected = new Set(value)
  const toggle = (id: number) => {
    const next = new Set(selected)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    onChange([...next].sort((a, b) => a - b))
  }
  return (
    <label style={{ ...labelStyle, gridColumn: '1 / -1' }}>
      <span style={titleStyle}>{label}</span>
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

// ─── rule editor ─────────────────────────────────────────────────────────────

function RateEditor({
  draft,
  roles,
  onClose,
  onSaved,
  onError,
}: {
  draft: RateDraft
  roles: RoleView[]
  onClose: () => void
  onSaved: (msg: string) => void
  onError: (msg: string) => void
}) {
  const [d, setD] = useState<RateDraft>(draft)
  const [saving, setSaving] = useState(false)
  const set = <K extends keyof RateDraft>(k: K, v: RateDraft[K]) => setD((old) => ({ ...old, [k]: v }))

  const save = async () => {
    setSaving(true)
    const body = {
      label: d.label,
      enabled: d.enabled,
      from_role_ids: d.from_role_ids,
      to_role_ids: d.to_role_ids,
      priority: Math.floor(d.priority || 0),
      message_price: Math.max(0, Math.floor(d.message_price || 0)),
      message_unit: d.message_unit,
      audio_price: Math.max(0, Math.floor(d.audio_price || 0)),
      audio_unit: d.audio_unit,
      video_price: Math.max(0, Math.floor(d.video_price || 0)),
      video_unit: d.video_unit,
    }
    const r = d.id ? await put<Rate>(`/v1/admin/paid-contact/rates/${d.id}`, body) : await post<Rate>('/v1/admin/paid-contact/rates', body)
    setSaving(false)
    if (!r.ok) {
      onError(r.message)
      return
    }
    onSaved(d.id ? `"${d.label}" updated.` : `"${d.label}" created.`)
  }

  return (
    <Card>
      <h2 style={{ marginTop: 0 }}>{d.id ? `Edit rule: ${draft.label}` : 'New rate rule'}</h2>
      <div className="form-grid">
        <Field
          label="Label"
          hint='Shown to users on their policy card, e.g. "Fans messaging hosts".'
          value={d.label}
          maxLength={80}
          onChange={(e) => set('label', e.target.value)}
        />
        <label style={labelStyle}>
          <span style={titleStyle}>Enabled</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input type="checkbox" checked={d.enabled} onChange={(e) => set('enabled', e.target.checked)} />
            <span style={{ fontSize: 13 }}>{d.enabled ? 'Applies' : 'Off (ignored)'}</span>
          </label>
        </label>
        <RoleChips
          label="From: the sender holds any of these roles"
          help="Leave empty for everyone."
          value={d.from_role_ids}
          roles={roles}
          onChange={(v) => set('from_role_ids', v)}
        />
        <RoleChips
          label="To: the receiver holds any of these roles"
          help="Leave empty for everyone."
          value={d.to_role_ids}
          roles={roles}
          onChange={(v) => set('to_role_ids', v)}
        />
        <PriceField
          label="Message"
          price={d.message_price}
          unit={d.message_unit}
          units={[
            ['message', 'per message'],
            ['conversation', 'per conversation (one-time unlock)'],
          ]}
          onPrice={(v) => set('message_price', v)}
          onUnit={(v) => set('message_unit', v as RateDraft['message_unit'])}
        />
        <PriceField
          label="Audio call"
          price={d.audio_price}
          unit={d.audio_unit}
          units={[
            ['minute', 'per minute'],
            ['call', 'per call'],
          ]}
          onPrice={(v) => set('audio_price', v)}
          onUnit={(v) => set('audio_unit', v as RateDraft['audio_unit'])}
        />
        <PriceField
          label="Video call"
          price={d.video_price}
          unit={d.video_unit}
          units={[
            ['minute', 'per minute'],
            ['call', 'per call'],
          ]}
          onPrice={(v) => set('video_price', v)}
          onUnit={(v) => set('video_unit', v as RateDraft['video_unit'])}
        />
        <Field
          label="Priority"
          hint="When several rules match, the highest priority wins (ties: oldest rule)."
          type="number"
          min={-1000}
          max={1000}
          value={String(d.priority)}
          onChange={(e) => set('priority', Math.floor(Number(e.target.value) || 0))}
        />
      </div>
      <div className="form-actions">
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
        <Button loading={saving} onClick={() => void save()}>
          {d.id ? 'Save rule' : 'Create rule'}
        </Button>
      </div>
    </Card>
  )
}

function PriceField({
  label,
  price,
  unit,
  units,
  onPrice,
  onUnit,
}: {
  label: string
  price: number
  unit: string
  units: [string, string][]
  onPrice: (v: number) => void
  onUnit: (v: string) => void
}) {
  return (
    <label style={labelStyle}>
      <span style={titleStyle}>{label}</span>
      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8 }}>
        <input
          type="number"
          min={0}
          value={String(price)}
          onChange={(e) => onPrice(Math.max(0, Math.floor(Number(e.target.value) || 0)))}
          style={{ ...selectStyle, height: 'var(--field-h)', fontSize: 14 }}
        />
        <select style={{ ...selectStyle, height: 'var(--field-h)' }} value={unit} onChange={(e) => onUnit(e.target.value)}>
          {units.map(([v, l]) => (
            <option key={v} value={v}>
              {l}
            </option>
          ))}
        </select>
      </div>
      <span className="muted" style={{ fontSize: 12 }}>
        0 = free.
      </span>
    </label>
  )
}

// ─── user-set rates ──────────────────────────────────────────────────────────

function UserRatesCard({ currency }: { currency: string }) {
  const [rows, setRows] = useState<UserRate[]>([])
  const [loading, setLoading] = useState(true)
  const [more, setMore] = useState(false)

  const load = useCallback(async (before: string, append: boolean) => {
    setLoading(true)
    const r = await get<{ user_rates: UserRate[] }>(`/v1/admin/paid-contact/user-rates?limit=50${before ? `&before=${before}` : ''}`)
    setLoading(false)
    if (!r.ok) return
    const got = r.data.user_rates || []
    setRows((old) => (append ? [...old, ...got] : got))
    setMore(got.length === 50)
  }, [])

  useEffect(() => {
    void load('', false)
  }, [load])

  return (
    <Card title="Users with their own rates">
      {loading && rows.length === 0 ? (
        <PageLoader label="Loading…" />
      ) : rows.length === 0 ? (
        <p className="muted">Nobody has set their own rates (or user-set rates are off).</p>
      ) : (
        <>
          <table className="data-table" style={{ width: '100%' }}>
            <thead>
              <tr>
                <th>User</th>
                <th>Message</th>
                <th>Audio</th>
                <th>Video</th>
                <th>Updated</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((u) => (
                <tr key={u.user_id}>
                  <td>
                    <Link to={`/users/${u.user_id}/ledger`}>@{u.username}</Link>
                    {u.full_name ? <span className="muted"> · {u.full_name}</span> : null}
                  </td>
                  <td className="nowrap">{priceText(u.message_price, u.message_unit, currency)}</td>
                  <td className="nowrap">{priceText(u.audio_price, u.audio_unit, currency)}</td>
                  <td className="nowrap">{priceText(u.video_price, u.video_unit, currency)}</td>
                  <td className="nowrap">{new Date(u.updated_at).toLocaleString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {more ? (
            <div className="form-actions">
              <Button variant="ghost" loading={loading} onClick={() => void load(rows[rows.length - 1].user_id, true)}>
                Load more
              </Button>
            </div>
          ) : null}
        </>
      )}
    </Card>
  )
}

// ─── charges ledger ──────────────────────────────────────────────────────────

function ChargesCard() {
  const [userID, setUserID] = useState('')
  const [status, setStatus] = useState('')
  const [rows, setRows] = useState<Charge[]>([])
  const [loading, setLoading] = useState(false)
  const [more, setMore] = useState(false)
  const [error, setError] = useState('')

  const load = useCallback(
    async (before: string, append: boolean) => {
      setLoading(true)
      setError('')
      const qs = new URLSearchParams({ limit: '50' })
      if (userID.trim()) qs.set('user_id', userID.trim())
      if (status) qs.set('status', status)
      if (before) qs.set('before', before)
      const r = await get<{ charges: Charge[] }>(`/v1/admin/paid-contact/charges?${qs}`)
      setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      const got = r.data.charges || []
      setRows((old) => (append ? [...old, ...got] : got))
      setMore(got.length === 50)
    },
    [userID, status],
  )

  useEffect(() => {
    void load('', false)
  }, [load])

  return (
    <Card title="Charges">
      <div className="form-grid" style={{ marginBottom: 12 }}>
        <Field label="User id (payer or receiver)" value={userID} onChange={(e) => setUserID(e.target.value)} placeholder="Any" />
        <label style={labelStyle}>
          <span style={titleStyle}>Status</span>
          <select style={selectStyle} value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">Any</option>
            <option value="paid">Paid (credited)</option>
            <option value="claimable">Claimable</option>
            <option value="claimed">Claimed</option>
            <option value="expired">Expired</option>
          </select>
        </label>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {rows.length === 0 && !loading ? (
        <p className="muted">No charges match.</p>
      ) : (
        <table className="data-table" style={{ width: '100%' }}>
          <thead>
            <tr>
              <th>When</th>
              <th>What</th>
              <th>Payer</th>
              <th>Receiver</th>
              <th>Paid</th>
              <th>Fee</th>
              <th>Receiver gets</th>
              <th>Status</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((c) => (
              <tr key={c.id}>
                <td className="nowrap">{new Date(c.created_at).toLocaleString()}</td>
                <td className="nowrap">
                  {chargeLabel(c)}
                  {c.promo ? <span className="chip" style={{ marginLeft: 6 }}>promo</span> : null}
                </td>
                <td className="nowrap">
                  <Link to={`/users/${c.payer_id}/ledger`}>#{c.payer_id}</Link>
                </td>
                <td className="nowrap">
                  <Link to={`/users/${c.earner_id}/ledger`}>#{c.earner_id}</Link>
                </td>
                <td className="nowrap">
                  {fmt.format(c.amount)} {c.debit_currency}
                </td>
                <td className="nowrap">{c.fee ? `${fmt.format(c.fee)} ${c.credit_currency}` : '—'}</td>
                <td className="nowrap">
                  {fmt.format(c.net)} {c.credit_currency}
                </td>
                <td className="nowrap">
                  <span className={`chip${c.status === 'paid' || c.status === 'claimed' ? ' is-active' : ''}`}>{c.status}</span>
                  {c.status === 'claimable' && c.expires_at ? (
                    <div className="muted" style={{ fontSize: 11 }}>
                      until {new Date(c.expires_at).toLocaleDateString()}
                    </div>
                  ) : null}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {more ? (
        <div className="form-actions">
          <Button variant="ghost" loading={loading} onClick={() => void load(rows[rows.length - 1].id, true)}>
            Load more
          </Button>
        </div>
      ) : null}
    </Card>
  )
}

function chargeLabel(c: Charge) {
  if (c.channel === 'message') return c.unit === 'conversation' ? 'Chat unlock' : 'Message'
  const kind = c.channel === 'video' ? 'Video call' : 'Audio call'
  return c.unit === 'minute' ? `${kind} · min ${c.minute}` : kind
}
