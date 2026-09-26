import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { del, get, put, putBytes } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Field, TextArea } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

type FcmStatus = {
  configured: boolean
  project_id?: string
  default?: string
  account_ids?: string[]
}

type Branding = {
  app_name: string
  web_url: string
  favicon_key: string
  default_avatar_key: string
  referral_code_length: number
  fcm: FcmStatus
}

export function SettingsPage() {
  const { can, mediaBase, refreshConfig } = useAuth()
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const [appName, setAppName] = useState('')
  const [webUrl, setWebUrl] = useState('')
  const [faviconKey, setFaviconKey] = useState('')
  const [avatarKey, setAvatarKey] = useState('')
  const [length, setLength] = useState(5)
  const [fcm, setFcm] = useState<FcmStatus>({ configured: false })
  const [fcmJson, setFcmJson] = useState('{}')

  const faviconRef = useRef<HTMLInputElement>(null)
  const avatarRef = useRef<HTMLInputElement>(null)

  const apply = (d: Branding) => {
    setAppName(d.app_name || '')
    setWebUrl(d.web_url || '')
    setFaviconKey(d.favicon_key || '')
    setAvatarKey(d.default_avatar_key || '')
    setLength(d.referral_code_length || 5)
    setFcm(d.fcm || { configured: false })
  }

  const load = useCallback(async () => {
    const r = await get<Branding>('/v1/admin/settings')
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    apply(r.data)
  }, [])

  useEffect(() => {
    if (can('admin.manage_settings')) void load()
    else setLoading(false)
  }, [can, load])

  const saveBranding = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    const r = await put<Branding>('/v1/admin/settings', {
      app_name: appName.trim(),
      web_url: webUrl.trim(),
      referral_code_length: length,
    })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    apply(r.data)
    await refreshConfig()
    setOk('Branding saved.')
  }

  const uploadBrand = async (kind: 'favicon' | 'avatar', file: File | null) => {
    if (!file) return
    setBusy(true)
    setError('')
    setOk('')
    const ext = file.name.includes('.') ? file.name.split('.').pop() : ''
    const r = await putBytes<Branding & { key: string }>(
      `/v1/admin/settings/branding/upload?kind=${kind}&ext=${encodeURIComponent(ext || '')}`,
      file,
      file.type || 'application/octet-stream',
    )
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    if (kind === 'favicon') setFaviconKey(r.data.key || r.data.favicon_key)
    else setAvatarKey(r.data.key || r.data.default_avatar_key)
    await refreshConfig()
    setOk(kind === 'favicon' ? 'Favicon updated.' : 'Default profile image updated.')
  }

  const clearImage = async (kind: 'favicon' | 'avatar') => {
    setBusy(true)
    setError('')
    setOk('')
    const body =
      kind === 'favicon' ? { favicon_key: '' } : { default_avatar_key: '' }
    const r = await put<Branding>('/v1/admin/settings', body)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    apply(r.data)
    await refreshConfig()
    setOk(kind === 'favicon' ? 'Favicon cleared.' : 'Default profile image cleared.')
  }

  const saveFcm = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    let body: string
    try {
      const parsed = JSON.parse(fcmJson || '{}') as unknown
      body = JSON.stringify(parsed)
    } catch {
      setBusy(false)
      setError('Firebase JSON is not valid.')
      return
    }
    const r = await put<{ fcm: FcmStatus }>('/v1/admin/settings/push/fcm', JSON.parse(body))
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setFcm(r.data.fcm)
    setFcmJson('{}')
    setOk('Firebase credentials saved.')
  }

  const clearFcm = async () => {
    if (!window.confirm('Clear Firebase credentials? Push notifications will stop until you paste a new JSON.')) {
      return
    }
    setBusy(true)
    setError('')
    setOk('')
    const r = await del<{ fcm: FcmStatus }>('/v1/admin/settings/push/fcm')
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setFcm(r.data.fcm)
    setFcmJson('{}')
    setOk('Firebase credentials cleared.')
  }

  if (loading) return <PageLoader label="Loading settings…" />

  const faviconUrl = mediaUrl(mediaBase, faviconKey)
  const avatarUrl = mediaUrl(mediaBase, avatarKey)

  return (
    <div className="settings-page">
      <div className="page-head">
        <h1>Settings</h1>
        <p>App name, icons, referral codes, and Firebase push credentials.</p>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <div className="settings-scroll">
        <div className="settings-grid">
          <section className="settings-card">
            <header>
              <h2>App branding</h2>
              <p>Name and icons shown across the product.</p>
            </header>
            <form className="settings-form" onSubmit={(e) => void saveBranding(e)}>
              <Field
                label="App name"
                value={appName}
                onChange={(e) => setAppName(e.target.value)}
                maxLength={64}
                required
              />
              <Field
                label="Website URL"
                hint="Where shared profile and post links point. Blank uses APP_WEB_URL from the server environment."
                placeholder="https://example.com"
                value={webUrl}
                onChange={(e) => setWebUrl(e.target.value)}
                maxLength={200}
              />
              <div className="brand-row">
                <div className="brand-pick">
                  <span className="brand-label">Favicon</span>
                  <button
                    type="button"
                    className="brand-thumb"
                    onClick={() => faviconRef.current?.click()}
                    disabled={busy}
                    title="Click to upload favicon"
                  >
                    {faviconUrl ? <img src={faviconUrl} alt="" /> : <span>Click to set</span>}
                  </button>
                  <input
                    ref={faviconRef}
                    type="file"
                    accept="image/png,image/jpeg,image/webp,image/svg+xml,image/x-icon,.ico"
                    hidden
                    onChange={(e) => void uploadBrand('favicon', e.target.files?.[0] || null)}
                  />
                  {faviconKey ? (
                    <Button type="button" size="sm" variant="ghost" onClick={() => void clearImage('favicon')} disabled={busy}>
                      Clear
                    </Button>
                  ) : null}
                </div>
                <div className="brand-pick">
                  <span className="brand-label">Default profile</span>
                  <button
                    type="button"
                    className="brand-thumb brand-thumb-lg"
                    onClick={() => avatarRef.current?.click()}
                    disabled={busy}
                    title="Click to upload default profile image"
                  >
                    {avatarUrl ? <img src={avatarUrl} alt="" /> : <span>Click to set</span>}
                  </button>
                  <input
                    ref={avatarRef}
                    type="file"
                    accept="image/png,image/jpeg,image/webp,image/gif"
                    hidden
                    onChange={(e) => void uploadBrand('avatar', e.target.files?.[0] || null)}
                  />
                  {avatarKey ? (
                    <Button type="button" size="sm" variant="ghost" onClick={() => void clearImage('avatar')} disabled={busy}>
                      Clear
                    </Button>
                  ) : null}
                </div>
              </div>
              <div className="form-actions">
                <Button type="submit" size="sm" loading={busy}>
                  Save name
                </Button>
              </div>
            </form>
          </section>

          <section className="settings-card">
            <header>
              <h2>Referral codes</h2>
              <p>Length for new invite codes (3–12).</p>
            </header>
            <form
              className="settings-form"
              onSubmit={(e) => {
                e.preventDefault()
                void saveBranding(e)
              }}
            >
              <Field
                label="Code length"
                type="number"
                min={3}
                max={12}
                value={length}
                onChange={(e) => setLength(Number(e.target.value) || 5)}
                required
              />
              <div className="form-actions">
                <Button type="submit" size="sm" loading={busy}>
                  Save
                </Button>
              </div>
            </form>
          </section>

          <section className="settings-card settings-card-wide">
            <header>
              <h2>Firebase (FCM)</h2>
              <p>
                Paste the service-account JSON from Firebase Console. Secrets are never shown after save.
                {fcm.configured
                  ? ` Currently on project ${fcm.project_id || '—'}.`
                  : ' Not configured yet.'}
              </p>
            </header>
            <form className="settings-form" onSubmit={(e) => void saveFcm(e)}>
              <TextArea
                label="Credentials JSON"
                value={fcmJson}
                onChange={(e) => setFcmJson(e.target.value)}
                spellCheck={false}
                style={{ fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace', fontSize: 12, minHeight: 140 }}
                hint='Default is {}. Paste a full service_account object, then Save.'
              />
              <div className="form-actions">
                <Button type="submit" size="sm" loading={busy}>
                  Save credentials
                </Button>
                {fcm.configured ? (
                  <Button type="button" size="sm" variant="ghost" onClick={() => void clearFcm()} disabled={busy}>
                    Clear
                  </Button>
                ) : null}
              </div>
            </form>
          </section>
        </div>
      </div>
    </div>
  )
}
