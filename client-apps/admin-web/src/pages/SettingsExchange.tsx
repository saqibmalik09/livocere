import { useCallback, useEffect, useState, type CSSProperties } from 'react'
import { get, put } from '../lib/api'
import { rolesApi, type RoleView } from '../lib/roles'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { ControlField, type Control } from './SettingsSellers'

export type ExchangeRule = {
  from_currency: string
  to_currency: string
  rate_bps: number
  fee_bps: number
  min_amount: number
  max_amount: number
  window_days: number
  window_max: number
  enabled: boolean
}

type SettingsPayload = {
  values: Record<string, boolean | number | string>
  controls: Control[]
  rules: ExchangeRule[]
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

const emptyRule = (): ExchangeRule => ({
  from_currency: 'beans',
  to_currency: 'coins',
  rate_bps: 10000,
  fee_bps: 300,
  min_amount: 1,
  max_amount: 0,
  window_days: 1,
  window_max: 0,
  enabled: true,
})

/**
 * Exchange control panel: the master switch, role allowlist, fee account,
 * and the conversion pairs — rate, fee and limits per pair. A pair the user
 * converts at the configured rate minus the fee, instantly. Entirely
 * separate from Transfer settings.
 */
export function SettingsExchangePage() {
  const [controls, setControls] = useState<Control[]>([])
  const [values, setValues] = useState<Record<string, boolean | number | string>>({})
  const [rules, setRules] = useState<ExchangeRule[]>([])
  const [roles, setRoles] = useState<RoleView[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    const [r, rr] = await Promise.all([get<SettingsPayload>('/v1/admin/settings/exchange'), rolesApi.list()])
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

  const setRule = (i: number, patch: Partial<ExchangeRule>) => {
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
    const r = await put<SettingsPayload>('/v1/admin/settings/exchange', body)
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
        <PageLoader label="Loading exchange settings…" />
      </div>
    )
  }

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Exchange settings</h1>
          <p>
            Currency exchange with the system: users convert their own balance (e.g. beans → coins) instantly, at the
            rate you set, minus the fee you set. Different feature from transfers — no second user involved.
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
          <h2 style={{ margin: 0, fontSize: 15 }}>Conversion pairs</h2>
          <Button size="sm" variant="secondary" onClick={() => setRules((old) => [...old, emptyRule()])}>
            + Add pair
          </Button>
        </div>
        <p className="muted" style={{ margin: '0 0 12px', fontSize: 13 }}>
          Rate 10000 bps = 1:1 (5000 = half, 20000 = double). Fee 300 bps = 3%, taken from the converted amount. Max 0
          = no per-exchange cap; cap 0 = no rolling-window cap.
        </p>
        {rules.length === 0 ? (
          <p className="muted">No pairs yet — nobody can exchange until at least one pair exists.</p>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            {rules.map((rule, i) => (
              <PairRow
                key={i}
                rule={rule}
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
    </div>
  )
}

function PairRow({
  rule,
  onChange,
  onRemove,
}: {
  rule: ExchangeRule
  onChange: (patch: Partial<ExchangeRule>) => void
  onRemove: () => void
}) {
  return (
    <div style={{ border: '1px solid var(--line)', borderRadius: 10, padding: 12 }}>
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'flex-end' }}>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>From</span>
          <select style={selectStyle} value={rule.from_currency} onChange={(e) => onChange({ from_currency: e.target.value })}>
            {CURRENCIES.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </select>
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>To</span>
          <select style={selectStyle} value={rule.to_currency} onChange={(e) => onChange({ to_currency: e.target.value })}>
            {CURRENCIES.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </select>
        </label>
        <Field
          label="Rate (bps)"
          type="number"
          min={1}
          value={String(rule.rate_bps)}
          onChange={(e) => onChange({ rate_bps: Math.floor(Number(e.target.value) || 0) })}
        />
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
        <label style={{ display: 'flex', alignItems: 'center', gap: 6, cursor: 'pointer', fontSize: 13, height: 36 }}>
          <input type="checkbox" checked={rule.enabled} onChange={(e) => onChange({ enabled: e.target.checked })} />
          Enabled
        </label>
        <Button size="sm" variant="ghost" onClick={onRemove}>
          Remove
        </Button>
      </div>
    </div>
  )
}
