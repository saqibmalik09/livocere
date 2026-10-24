import { useCallback, useEffect, useState, type CSSProperties } from 'react'
import { get, put } from '../lib/api'
import { rolesApi, type RoleView } from '../lib/roles'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { ControlField, type Control } from './SettingsSellers'

export type TransferRule = {
  role_id: number
  target_role_ids: number[]
  debit_currency: string
  credit_currency: string
  fee_bps: number
  min_amount: number
  max_amount: number
  window_days: number
  window_max: number
}

type SettingsPayload = {
  values: Record<string, boolean | number | string>
  controls: Control[]
  rules: TransferRule[]
}

type Limits = {
  user_id?: string | number
  send_max: number
  send_window_days: number
  recv_max: number
  recv_window_days: number
  note: string
}

const CURRENCIES = ['coins', 'diamonds', 'beans']

const selectStyle: CSSProperties = {
  height: 36,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 10px',
  background: 'var(--surface)',
  fontSize: 13,
}

const emptyRule = (): TransferRule => ({
  role_id: 0,
  target_role_ids: [],
  debit_currency: 'coins',
  credit_currency: 'coins',
  fee_bps: 0,
  min_amount: 1,
  max_amount: 0,
  window_days: 1,
  window_max: 0,
})

/**
 * Transfer control panel: the master switch and global controls, plus the
 * role rules — which role sends which currency to whom, at what fee, inside
 * which limits. Separate from Exchange settings by design.
 */
export function SettingsTransferPage() {
  const [controls, setControls] = useState<Control[]>([])
  const [values, setValues] = useState<Record<string, boolean | number | string>>({})
  const [rules, setRules] = useState<TransferRule[]>([])
  const [roles, setRoles] = useState<RoleView[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    const [r, rr] = await Promise.all([get<SettingsPayload>('/v1/admin/settings/transfer'), rolesApi.list()])
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setControls(r.data.controls || [])
    setValues(r.data.values || {})
    setRules(r.data.rules || [])
    if (rr.ok) setRoles((rr.data.items || []).filter((x) => x.status === 2))
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const set = (name: string, v: boolean | number | string) => {
    setValues((old) => ({ ...old, [name]: v }))
    setOk('')
  }

  const setRule = (i: number, patch: Partial<TransferRule>) => {
    setRules((old) => old.map((r, j) => (j === i ? { ...r, ...patch } : r)))
    setOk('')
  }

  const save = async () => {
    setSaving(true)
    setError('')
    setOk('')
    const body: Record<string, unknown> = { rules }
    for (const c of controls) {
      const v = values[c.name]
      if (v === undefined) continue
      body[c.name] = c.kind === 'int' ? Math.floor(Number(v) || 0) : v
    }
    const r = await put<SettingsPayload>('/v1/admin/settings/transfer', body)
    setSaving(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setValues(r.data.values || {})
    setRules(r.data.rules || [])
    setOk('Saved. Changes apply immediately.')
  }

  if (loading) {
    return (
      <div className="withdraw-page">
        <PageLoader label="Loading transfer settings…" />
      </div>
    )
  }

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Transfer settings</h1>
          <p>
            User-to-user transfers: the master switch, the fee account, and one rule per sender role — which currency
            they send, which currency the receiver gets, the fee, and the limits. The first rule matching a sender's
            roles wins, so order matters.
          </p>
        </div>
        <Button loading={saving} onClick={() => void save()}>
          Save all
        </Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <Card>
        <h2 style={{ margin: '0 0 12px', fontSize: 15 }}>General</h2>
        <div className="form-grid">
          {controls.map((c) => (
            <ControlField key={c.name} control={c} value={values[c.name]} roles={roles} onChange={(v) => set(c.name, v)} />
          ))}
        </div>
      </Card>

      <Card>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 8 }}>
          <h2 style={{ margin: 0, fontSize: 15 }}>Role rules</h2>
          <Button size="sm" variant="secondary" onClick={() => setRules((old) => [...old, emptyRule()])}>
            + Add rule
          </Button>
        </div>
        <p className="muted" style={{ margin: '0 0 12px', fontSize: 13 }}>
          Fee is basis points: 100 = 1%, 300 = 3%, max 5000. Max 0 = no per-transfer cap; cap 0 = no rolling-window
          cap. Leave receiver roles empty to allow sending to anyone.
        </p>
        {rules.length === 0 ? (
          <p className="muted">No rules yet — nobody can send until at least one role rule exists.</p>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            {rules.map((rule, i) => (
              <RuleRow
                key={i}
                rule={rule}
                roles={roles}
                onChange={(patch) => setRule(i, patch)}
                onRemove={() => setRules((old) => old.filter((_, j) => j !== i))}
              />
            ))}
          </div>
        )}
        <div className="form-actions">
          <Button loading={saving} onClick={() => void save()}>
            Save all
          </Button>
        </div>
      </Card>

      <LimitsCard />
    </div>
  )
}

function RuleRow({
  rule,
  roles,
  onChange,
  onRemove,
}: {
  rule: TransferRule
  roles: RoleView[]
  onChange: (patch: Partial<TransferRule>) => void
  onRemove: () => void
}) {
  const targets = new Set(rule.target_role_ids || [])
  const toggleTarget = (id: number) => {
    const next = new Set(targets)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    onChange({ target_role_ids: [...next].sort((a, b) => a - b) })
  }
  return (
    <div style={{ border: '1px solid var(--line)', borderRadius: 10, padding: 12 }}>
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'flex-end' }}>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Sender role</span>
          <select style={selectStyle} value={rule.role_id} onChange={(e) => onChange({ role_id: Number(e.target.value) })}>
            <option value={0}>Pick a role…</option>
            {roles.map((r) => (
              <option key={r.id} value={r.id}>
                {r.title || r.name} #{r.id}
              </option>
            ))}
          </select>
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Sender pays</span>
          <select
            style={selectStyle}
            value={rule.debit_currency}
            onChange={(e) => onChange({ debit_currency: e.target.value })}
          >
            {CURRENCIES.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </select>
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Receiver gets</span>
          <select
            style={selectStyle}
            value={rule.credit_currency}
            onChange={(e) => onChange({ credit_currency: e.target.value })}
          >
            {CURRENCIES.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </select>
        </label>
        <Field
          label="Fee (bps)"
          type="number"
          min={0}
          max={5000}
          value={String(rule.fee_bps)}
          onChange={(e) => onChange({ fee_bps: Math.floor(Number(e.target.value) || 0) })}
        />
        <Field
          label="Min"
          type="number"
          min={1}
          value={String(rule.min_amount)}
          onChange={(e) => onChange({ min_amount: Math.floor(Number(e.target.value) || 0) })}
        />
        <Field
          label="Max (0 = none)"
          type="number"
          min={0}
          value={String(rule.max_amount)}
          onChange={(e) => onChange({ max_amount: Math.floor(Number(e.target.value) || 0) })}
        />
        <Field
          label="Cap / window"
          type="number"
          min={0}
          value={String(rule.window_max)}
          onChange={(e) => onChange({ window_max: Math.floor(Number(e.target.value) || 0) })}
        />
        <Field
          label="Window days"
          type="number"
          min={1}
          max={365}
          value={String(rule.window_days)}
          onChange={(e) => onChange({ window_days: Math.floor(Number(e.target.value) || 1) })}
        />
        <Button size="sm" variant="ghost" onClick={onRemove}>
          Remove
        </Button>
      </div>
      <div style={{ marginTop: 10 }}>
        <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>
          Receiver roles (empty = anyone)
        </span>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, marginTop: 6 }}>
          {roles.map((r) => (
            <button
              key={r.id}
              type="button"
              style={{
                cursor: 'pointer',
                border: targets.has(r.id) ? '1px solid var(--brand, #4f46e5)' : '1px solid var(--line)',
                background: targets.has(r.id) ? 'var(--brand-soft, #eef2ff)' : 'var(--surface)',
                borderRadius: 999,
                padding: '4px 12px',
                fontSize: 13,
              }}
              onClick={() => toggleTarget(r.id)}
            >
              {r.title || r.name} <span className="muted">#{r.id}</span>
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}

/** Per-user send/receive override: look a user up by id, read and set. */
function LimitsCard() {
  const [userID, setUserID] = useState('')
  const [limits, setLimits] = useState<Limits | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const lookup = async () => {
    const id = userID.trim().replace(/^#/, '')
    if (!id) return
    setBusy(true)
    setError('')
    setOk('')
    const r = await get<Limits>(`/v1/admin/transfers/limits/${id}`)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      setLimits(null)
      return
    }
    setLimits(r.data)
  }

  const save = async () => {
    if (!limits) return
    const id = userID.trim().replace(/^#/, '')
    setBusy(true)
    setError('')
    setOk('')
    const r = await put<Limits>(`/v1/admin/transfers/limits/${id}`, limits)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setLimits(r.data)
    setOk('Limits saved.')
  }

  return (
    <Card>
      <h2 style={{ margin: '0 0 8px', fontSize: 15 }}>Per-user limit override</h2>
      <p className="muted" style={{ margin: '0 0 12px', fontSize: 13 }}>
        Caps a single user tighter than their role rule. 0 = no override. The sender sees the receiver's remaining
        receive allowance before sending.
      </p>
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      <div style={{ display: 'flex', gap: 8, alignItems: 'flex-end', flexWrap: 'wrap' }}>
        <Field label="User id" placeholder="#id" value={userID} onChange={(e) => setUserID(e.target.value)} />
        <Button size="sm" variant="secondary" loading={busy && !limits} onClick={() => void lookup()}>
          Look up
        </Button>
      </div>
      {limits ? (
        <div style={{ display: 'flex', gap: 8, alignItems: 'flex-end', flexWrap: 'wrap', marginTop: 12 }}>
          <Field
            label="Send cap"
            type="number"
            min={0}
            value={String(limits.send_max)}
            onChange={(e) => setLimits({ ...limits, send_max: Math.floor(Number(e.target.value) || 0) })}
          />
          <Field
            label="Send window (days)"
            type="number"
            min={1}
            max={365}
            value={String(limits.send_window_days)}
            onChange={(e) => setLimits({ ...limits, send_window_days: Math.floor(Number(e.target.value) || 1) })}
          />
          <Field
            label="Receive cap"
            type="number"
            min={0}
            value={String(limits.recv_max)}
            onChange={(e) => setLimits({ ...limits, recv_max: Math.floor(Number(e.target.value) || 0) })}
          />
          <Field
            label="Receive window (days)"
            type="number"
            min={1}
            max={365}
            value={String(limits.recv_window_days)}
            onChange={(e) => setLimits({ ...limits, recv_window_days: Math.floor(Number(e.target.value) || 1) })}
          />
          <Field
            label="Note"
            value={limits.note || ''}
            onChange={(e) => setLimits({ ...limits, note: e.target.value })}
            maxLength={200}
          />
          <Button size="sm" loading={busy} onClick={() => void save()}>
            Save limits
          </Button>
        </div>
      ) : null}
    </Card>
  )
}
