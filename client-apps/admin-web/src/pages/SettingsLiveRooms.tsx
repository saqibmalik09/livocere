import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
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

function parseIdCsv(raw: string): number[] {
  return raw
    .split(',')
    .map((s) => Number(s.trim()))
    .filter((n) => n > 0)
}

/** Stored as {roleId: seconds}; UI is minutes. 0 / missing = no auto-close. */
function parseLimitMins(raw: string): Record<number, number> {
  try {
    const obj = JSON.parse(raw || '{}') as Record<string, number>
    const out: Record<number, number> = {}
    for (const [k, v] of Object.entries(obj)) {
      const id = Number(k)
      const sec = Number(v)
      if (id > 0 && Number.isFinite(sec) && sec > 0) out[id] = Math.round(sec / 60)
    }
    return out
  } catch {
    return {}
  }
}

/**
 * Who may leave a live they created without closing it, and how long the
 * room may stay after they leave. Roles are data — pick them here.
 */
export function SettingsLiveRooms() {
  const [controls, setControls] = useState<Control[]>([])
  const [values, setValues] = useState<Record<string, boolean | number | string>>({})
  const [roles, setRoles] = useState<RoleView[]>([])
  const [mins, setMins] = useState<Record<number, number>>({})
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    const [r, rr] = await Promise.all([get<SettingsPayload>('/v1/admin/settings/live-rooms'), rolesApi.list()])
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setControls(r.data.controls || [])
    setValues(r.data.values || {})
    setMins(parseLimitMins(String(r.data.values?.keep_open_limits || '{}')))
    if (rr.ok) setRoles((rr.data.items || []).filter((x) => x.status === 2))
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const set = (name: string, v: boolean | number | string) => {
    setValues((old) => ({ ...old, [name]: v }))
    setOk('')
  }

  const selectedIds = useMemo(() => parseIdCsv(String(values.keep_open_role_ids || '')), [values.keep_open_role_ids])
  const byId = useMemo(() => new Map(roles.map((r) => [r.id, r])), [roles])

  const save = async () => {
    setSaving(true)
    setError('')
    setOk('')
    const body: Record<string, boolean | number | string> = {}
    for (const c of controls) {
      if (c.name === 'keep_open_limits') continue
      const v = values[c.name]
      if (v === undefined) continue
      body[c.name] = v
    }
    const limits: Record<string, number> = {}
    for (const id of selectedIds) {
      const m = Math.max(0, Math.floor(Number(mins[id] || 0)))
      limits[String(id)] = m * 60
    }
    body.keep_open_limits = JSON.stringify(limits)
    const r = await put<SettingsPayload>('/v1/admin/settings/live-rooms', body)
    setSaving(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setValues(r.data.values || {})
    setMins(parseLimitMins(String(r.data.values?.keep_open_limits || '{}')))
    setOk('Saved. Hosts see the change on the next heartbeat.')
  }

  if (loading) {
    return (
      <div className="settings-page">
        <PageLoader label="Loading live room settings…" />
      </div>
    )
  }

  return (
    <div className="settings-page">
      <div className="page-head">
        <Link to="/settings" className="muted" style={{ fontSize: 13, fontWeight: 600 }}>
          ← Settings
        </Link>
        <h1>Leave without closing</h1>
        <p>
          Pick the roles that may leave a live they created without ending it. The host stays on their seat, other
          sitters stay, and the room stays joinable. Default: the room never auto-closes. Optionally set a leave-seat
          time per role; after that many minutes away the broadcast ends.
        </p>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      <Card>
        <div className="form-grid">
          {controls
            .filter((c) => c.name !== 'keep_open_limits')
            .map((c) => (
              <ControlField key={c.name} control={c} value={values[c.name]} roles={roles} onChange={(v) => set(c.name, v)} />
            ))}
        </div>
        {selectedIds.length > 0 ? (
          <div style={{ marginTop: 18 }}>
            <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 8 }}>Leave-seat time (minutes)</div>
            <p className="muted" style={{ fontSize: 12, margin: '0 0 10px' }}>
              0 = no limit (default). The shortest limit among the host’s selected roles is used.
            </p>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              {selectedIds.map((id) => {
                const role = byId.get(id)
                return (
                  <label key={id} style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                    <span style={{ flex: 1, minWidth: 0, fontSize: 13 }}>
                      {role?.title || role?.name || `Role #${id}`}
                      <span className="muted"> #{id}</span>
                    </span>
                    <input
                      type="number"
                      min={0}
                      max={43200}
                      step={1}
                      value={mins[id] ?? 0}
                      onChange={(e) => {
                        const n = Math.max(0, Math.floor(Number(e.target.value) || 0))
                        setMins((old) => ({ ...old, [id]: n }))
                        setOk('')
                      }}
                      style={{ width: 96, padding: '6px 8px', borderRadius: 8, border: '1px solid var(--line)' }}
                    />
                    <span className="muted" style={{ fontSize: 12, width: 72 }}>
                      {(mins[id] ?? 0) === 0 ? 'no limit' : 'min'}
                    </span>
                  </label>
                )
              })}
            </div>
          </div>
        ) : null}
        <div className="form-actions">
          <Button loading={saving} onClick={() => void save()}>
            Save
          </Button>
        </div>
      </Card>
    </div>
  )
}
