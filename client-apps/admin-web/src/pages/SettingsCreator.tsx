import { useCallback, useEffect, useState } from 'react'
import { get, put } from '../lib/api'
import { rolesApi, type RoleView } from '../lib/roles'
import { Button } from '../ui/Button'
import { Card } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { ControlField, type Control } from './SettingsSellers'

type SettingsPayload = {
  values: Record<string, boolean | number | string>
  controls: Control[]
}

/**
 * Creator rewards control panel: the program switch, who can gift posts and
 * who can earn, the payout currency, and the claim rules (direct vs claim,
 * minimum, maximum, window). Milestone rules live on their own page.
 */
export function SettingsCreatorPage() {
  const [controls, setControls] = useState<Control[]>([])
  const [values, setValues] = useState<Record<string, boolean | number | string>>({})
  const [roles, setRoles] = useState<RoleView[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    const [r, rr] = await Promise.all([get<SettingsPayload>('/v1/admin/settings/creator'), rolesApi.list()])
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setControls(r.data.controls || [])
    setValues(r.data.values || {})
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
    const body: Record<string, unknown> = {}
    for (const c of controls) {
      const v = values[c.name]
      if (v === undefined) continue
      body[c.name] = c.kind === 'int' ? Math.floor(Number(v) || 0) : v
    }
    const r = await put<SettingsPayload>('/v1/admin/settings/creator', body)
    setSaving(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setValues(r.data.values || {})
    setOk('Saved. Changes apply immediately.')
  }

  if (loading) {
    return (
      <div className="withdraw-page">
        <PageLoader label="Loading creator settings…" />
      </div>
    )
  }

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Creator rewards settings</h1>
          <p>
            Post gifting and creator earnings: the master switch, which roles can gift and earn, the payout currency,
            and whether earnings land instantly or wait to be claimed. Milestone bonuses are configured under Rules.
          </p>
        </div>
        <Button loading={saving} onClick={() => void save()}>
          Save all
        </Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <Card>
        <div className="form-grid">
          {controls.map((c) => (
            <ControlField key={c.name} control={c} value={values[c.name]} roles={roles} onChange={(v) => set(c.name, v)} />
          ))}
        </div>
        <div className="form-actions">
          <Button loading={saving} onClick={() => void save()}>
            Save all
          </Button>
        </div>
      </Card>
    </div>
  )
}
