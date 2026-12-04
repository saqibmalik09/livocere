import { useCallback, useEffect, useState, type CSSProperties } from 'react'
import { Link } from 'react-router-dom'
import { get, put } from '../lib/api'
import { Button } from '../ui/Button'
import { Card } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { ControlField, type Control } from './SettingsSellers'

const selectStyle: CSSProperties = {
  height: 36,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 10px',
  background: 'var(--surface)',
  fontSize: 13,
  width: '100%',
}

const PAY_IN: Record<string, string> = {
  stage: 'Each stage (own wallet)',
  coins: 'Coins',
  diamonds: 'Diamonds',
  beans: 'Beans',
}

type SettingsPayload = {
  values: Record<string, boolean | number | string>
  controls: Control[]
}

/**
 * PK ranking operator policy: master switch, how many days a climb lasts
 * (1 = daily, Stage 1 tomorrow), and which wallet cycle grants credit.
 * Stage amounts and gift gates stay on PK ranking.
 */
export function SettingsPkRank() {
  const [controls, setControls] = useState<Control[]>([])
  const [values, setValues] = useState<Record<string, boolean | number | string>>({})
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    const r = await get<SettingsPayload>('/v1/admin/settings/pk-rank')
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setControls(r.data.controls || [])
    setValues(r.data.values || {})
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
    const body: Record<string, boolean | number | string> = {}
    for (const c of controls) {
      const v = values[c.name]
      if (v === undefined) continue
      body[c.name] = v
    }
    const r = await put<SettingsPayload>('/v1/admin/settings/pk-rank', body)
    setSaving(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setValues(r.data.values || {})
    setOk('Saved. The next cycle uses this length and wallet; already-paid rewards stay as they were.')
  }

  if (loading) {
    return (
      <div className="settings-page">
        <PageLoader label="Loading PK ranking settings…" />
      </div>
    )
  }

  return (
    <div className="settings-page">
      <div className="page-head">
        <Link to="/settings" className="muted" style={{ fontSize: 13, fontWeight: 600 }}>
          ← Settings
        </Link>
        <h1>PK ranking</h1>
        <p>
          Master switch, daily vs multi-day ladder, and payout wallet for Random-PK stage
          grants. Stage amounts, gift gates and the ladder itself are edited under{' '}
          <Link to="/pk-ranking">PK ranking</Link>.
        </p>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <Card>
        <div className="form-grid">
          {controls.map((c) =>
            c.name === 'reward_currency' ? (
              <label key={c.name} style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>{c.label}</span>
                <select
                  style={selectStyle}
                  value={String(values[c.name] ?? 'stage')}
                  onChange={(e) => set(c.name, e.target.value)}
                >
                  {(c.options || Object.keys(PAY_IN)).map((o) => (
                    <option key={o} value={o}>
                      {PAY_IN[o] || o}
                    </option>
                  ))}
                </select>
                <span className="muted" style={{ fontSize: 12 }}>
                  {c.help}
                </span>
              </label>
            ) : (
              <ControlField key={c.name} control={c} value={values[c.name]} roles={[]} onChange={(v) => set(c.name, v)} />
            ),
          )}
        </div>
        <div className="form-actions">
          <Button loading={saving} onClick={() => void save()}>
            Save
          </Button>
        </div>
      </Card>
    </div>
  )
}
