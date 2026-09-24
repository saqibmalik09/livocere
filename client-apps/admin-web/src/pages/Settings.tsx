import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { get, put } from '../lib/api'
import { useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

export function SettingsPage() {
  const { can } = useAuth()
  const [length, setLength] = useState(5)
  const [busy, setBusy] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const load = useCallback(async () => {
    const r = await get<{ code_length: number }>('/v1/rbac/referral/settings')
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setLength(r.data.code_length)
  }, [])

  useEffect(() => {
    if (can('admin.manage_settings')) void load()
    else setLoading(false)
  }, [can, load])

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    const r = await put<{ code_length: number }>('/v1/rbac/referral/settings', { code_length: length })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setLength(r.data.code_length)
    setOk('Saved. New referral codes will use this length. Existing codes stay as they are.')
  }

  if (loading) return <PageLoader label="Loading settings…" />

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
      <div className="page-head">
        <h1>Settings</h1>
        <p>Platform options that apply to every role. Start with how long referral codes should be.</p>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <Card title="Referral codes">
        <p className="muted" style={{ marginTop: 0 }}>
          When someone holds a role that can invite others, we give them a short code to share. Agencies use an Admin’s
          code; Hosts use an Agency’s code. Set how many characters each new code should have (default 5).
        </p>
        <form className="form-grid" onSubmit={(e) => void onSubmit(e)} style={{ maxWidth: 360, marginTop: 14 }}>
          <Field
            label="Code length"
            type="number"
            min={3}
            max={12}
            value={length}
            onChange={(e) => setLength(Number(e.target.value) || 5)}
            hint="Between 3 and 12 characters"
            required
          />
          <div className="form-actions">
            <Button type="submit" loading={busy}>
              Save
            </Button>
          </div>
        </form>
      </Card>
    </div>
  )
}
