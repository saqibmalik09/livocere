import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, Route, Routes, useNavigate } from 'react-router-dom'
import { del, get, put, putBytes } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Field, TextArea } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

type FcmStatus = {
  configured: boolean
  project_id?: string
}

type FirebaseWeb = {
  configured: boolean
  project_id?: string
  config?: Record<string, unknown>
}

type Branding = {
  app_name: string
  web_url: string
  favicon_key: string
  default_avatar_key: string
  referral_code_length: number
  fcm: FcmStatus
  firebase_web?: FirebaseWeb
}

function BackLink() {
  return (
    <Link to="/settings" className="muted" style={{ fontSize: 13, fontWeight: 600 }}>
      ← Settings
    </Link>
  )
}

/** Settings hub: click a card to open the editor. */
export function SettingsPage() {
  return (
    <Routes>
      <Route index element={<SettingsHub />} />
      <Route path="branding" element={<SettingsBranding />} />
      <Route path="firebase" element={<SettingsFirebase />} />
      <Route path="referrals" element={<SettingsReferrals />} />
      <Route path="*" element={<SettingsHub />} />
    </Routes>
  )
}

function SettingsHub() {
  const [fcmOn, setFcmOn] = useState(false)
  const [webOn, setWebOn] = useState(false)
  const [appName, setAppName] = useState('')

  useEffect(() => {
    void (async () => {
      const r = await get<Branding>('/v1/admin/settings')
      if (!r.ok) return
      setAppName(r.data.app_name || '')
      setFcmOn(!!r.data.fcm?.configured)
      setWebOn(!!r.data.firebase_web?.configured)
    })()
  }, [])

  return (
    <div className="settings-page">
      <div className="page-head">
        <h1>Settings</h1>
        <p>Open a section to edit. Changes apply without a client release.</p>
      </div>
      <div className="settings-hub">
        <Link to="/settings/branding" className="settings-hub-card">
          <strong>App branding</strong>
          <span>App name, website URL, favicon, default profile image.</span>
          <em>{appName || 'Open →'}</em>
        </Link>
        <Link to="/settings/firebase" className="settings-hub-card">
          <strong>Firebase</strong>
          <span>Service account JSON for push, and web app config for clients.</span>
          <em>
            {fcmOn ? 'Service account on' : 'Service account off'}
            {' · '}
            {webOn ? 'Web config on' : 'Web config off'}
          </em>
        </Link>
        <Link to="/settings/referrals" className="settings-hub-card">
          <strong>Referral codes</strong>
          <span>Length of new invite codes.</span>
          <em>Open →</em>
        </Link>
      </div>
    </div>
  )
}

function SettingsBranding() {
  const { mediaBase, refreshConfig } = useAuth()
  const navigate = useNavigate()
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [appName, setAppName] = useState('')
  const [webUrl, setWebUrl] = useState('')
  const [faviconKey, setFaviconKey] = useState('')
  const [avatarKey, setAvatarKey] = useState('')
  const faviconRef = useRef<HTMLInputElement>(null)
  const avatarRef = useRef<HTMLInputElement>(null)

  const load = useCallback(async () => {
    const r = await get<Branding>('/v1/admin/settings')
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setAppName(r.data.app_name || '')
    setWebUrl(r.data.web_url || '')
    setFaviconKey(r.data.favicon_key || '')
    setAvatarKey(r.data.default_avatar_key || '')
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    const r = await put<Branding>('/v1/admin/settings', {
      app_name: appName.trim(),
      web_url: webUrl.trim(),
    })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setAppName(r.data.app_name || '')
    setWebUrl(r.data.web_url || '')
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
    setOk(kind === 'favicon' ? 'Favicon updated.' : 'Default profile updated.')
  }

  const clearImage = async (kind: 'favicon' | 'avatar') => {
    setBusy(true)
    setError('')
    setOk('')
    const body = kind === 'favicon' ? { favicon_key: '' } : { default_avatar_key: '' }
    const r = await put<Branding>('/v1/admin/settings', body)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    if (kind === 'favicon') setFaviconKey('')
    else setAvatarKey('')
    await refreshConfig()
    setOk(kind === 'favicon' ? 'Favicon cleared.' : 'Default profile cleared.')
  }

  if (loading) return <PageLoader label="Loading branding…" />

  const faviconUrl = mediaUrl(mediaBase, faviconKey)
  const avatarUrl = mediaUrl(mediaBase, avatarKey)

  return (
    <div className="settings-page">
      <div className="page-head">
        <BackLink />
        <h1>App branding</h1>
        <p>Name, website, favicon, and default profile used across the product.</p>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      <section className="settings-card settings-card-wide">
        <form className="settings-form" onSubmit={(e) => void save(e)}>
          <Field label="App name" value={appName} onChange={(e) => setAppName(e.target.value)} maxLength={64} required />
          <Field
            label="Website URL"
            hint="Shared profile and post links. Blank uses the server APP_WEB_URL."
            placeholder="https://example.com"
            value={webUrl}
            onChange={(e) => setWebUrl(e.target.value)}
            maxLength={200}
          />
          <div className="brand-row">
            <div className="brand-pick">
              <span className="brand-label">Favicon</span>
              <button type="button" className="brand-thumb" onClick={() => faviconRef.current?.click()} disabled={busy}>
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
            <Button type="button" size="sm" variant="ghost" onClick={() => navigate('/settings')}>
              Back
            </Button>
            <Button type="submit" size="sm" loading={busy}>
              Save branding
            </Button>
          </div>
        </form>
      </section>
    </div>
  )
}

function SettingsFirebase() {
  const navigate = useNavigate()
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [fcm, setFcm] = useState<FcmStatus>({ configured: false })
  const [web, setWeb] = useState<FirebaseWeb>({ configured: false })
  const [saJson, setSaJson] = useState('')
  const [webJson, setWebJson] = useState('')

  const load = useCallback(async () => {
    const r = await get<Branding>('/v1/admin/settings')
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setFcm(r.data.fcm || { configured: false })
    const fw = r.data.firebase_web || { configured: false }
    setWeb(fw)
    if (fw.config) setWebJson(JSON.stringify(fw.config, null, 2))
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const saveServiceAccount = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    let parsed: unknown
    try {
      parsed = JSON.parse(saJson || '{}')
    } catch {
      setBusy(false)
      setError('Service account JSON is not valid.')
      return
    }
    const r = await put<{ fcm: FcmStatus }>('/v1/admin/settings/push/fcm', parsed)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setFcm(r.data.fcm)
    setSaJson('')
    setOk('Service account saved. Key is never shown again.')
  }

  const clearServiceAccount = async () => {
    if (!window.confirm('Clear Firebase service account? Push stops until you paste a new JSON.')) return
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
    setOk('Service account cleared.')
  }

  const saveWebConfig = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    let body: string
    try {
      body = JSON.stringify(JSON.parse(webJson || '{}'))
    } catch {
      setBusy(false)
      setError('Web app config JSON is not valid.')
      return
    }
    const r = await put<{ firebase_web: FirebaseWeb }>('/v1/admin/settings/firebase/web', JSON.parse(body))
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setWeb(r.data.firebase_web)
    if (r.data.firebase_web?.config) setWebJson(JSON.stringify(r.data.firebase_web.config, null, 2))
    setOk('Web app config saved. Apps read it from /v1/config as firebase_web.')
  }

  const clearWebConfig = async () => {
    if (!window.confirm('Clear Firebase web config? Clients will get null until you paste again.')) return
    setBusy(true)
    setError('')
    setOk('')
    const r = await del<{ firebase_web: FirebaseWeb }>('/v1/admin/settings/firebase/web')
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setWeb(r.data.firebase_web)
    setWebJson('')
    setOk('Web app config cleared.')
  }

  if (loading) return <PageLoader label="Loading Firebase…" />

  return (
    <div className="settings-page">
      <div className="page-head">
        <BackLink />
        <h1>Firebase</h1>
        <p>Paste service-account JSON for server push, and web app config for clients.</p>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <div className="settings-grid">
        <section className="settings-card settings-card-wide">
          <header>
            <h2>Service account JSON</h2>
            <p>
              From Firebase Console → Project settings → Service accounts. Used for FCM push.
              {fcm.configured ? ` On project ${fcm.project_id || '—'}.` : ' Not configured.'}
            </p>
          </header>
          <form className="settings-form" onSubmit={(e) => void saveServiceAccount(e)}>
            <TextArea
              label="Paste service-account JSON"
              value={saJson}
              onChange={(e) => setSaJson(e.target.value)}
              spellCheck={false}
              placeholder='{ "type": "service_account", "project_id": "…", … }'
              style={{ fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace', fontSize: 12, minHeight: 140 }}
              hint={fcm.configured ? 'Leave blank to keep the current key. Paste a new object to replace it.' : 'Paste the full JSON, then Save.'}
            />
            <div className="form-actions">
              <Button type="submit" size="sm" loading={busy} disabled={!saJson.trim()}>
                Save service account
              </Button>
              {fcm.configured ? (
                <Button type="button" size="sm" variant="ghost" onClick={() => void clearServiceAccount()} disabled={busy}>
                  Clear
                </Button>
              ) : null}
            </div>
          </form>
        </section>

        <section className="settings-card settings-card-wide">
          <header>
            <h2>Web app config JSON</h2>
            <p>
              From Firebase Console → Project settings → Your apps → Web. Public config (apiKey, projectId, appId…).
              Apps load it from <code>/v1/config</code> as <code>firebase_web</code>.
              {web.configured ? ` Project ${web.project_id || '—'}.` : ' Not configured.'}
            </p>
          </header>
          <form className="settings-form" onSubmit={(e) => void saveWebConfig(e)}>
            <TextArea
              label="Paste web app config JSON"
              value={webJson}
              onChange={(e) => setWebJson(e.target.value)}
              spellCheck={false}
              placeholder='{ "apiKey": "…", "authDomain": "…", "projectId": "…", "appId": "…" }'
              style={{ fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace', fontSize: 12, minHeight: 140 }}
            />
            <div className="form-actions">
              <Button type="button" size="sm" variant="ghost" onClick={() => navigate('/settings')}>
                Back
              </Button>
              <Button type="submit" size="sm" loading={busy} disabled={!webJson.trim()}>
                Save web config
              </Button>
              {web.configured ? (
                <Button type="button" size="sm" variant="ghost" onClick={() => void clearWebConfig()} disabled={busy}>
                  Clear
                </Button>
              ) : null}
            </div>
          </form>
        </section>
      </div>
    </div>
  )
}

function SettingsReferrals() {
  const navigate = useNavigate()
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [length, setLength] = useState(5)

  useEffect(() => {
    void (async () => {
      const r = await get<Branding>('/v1/admin/settings')
      setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setLength(r.data.referral_code_length || 5)
    })()
  }, [])

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    const r = await put<Branding>('/v1/admin/settings', { referral_code_length: length })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setLength(r.data.referral_code_length || 5)
    setOk('Referral length saved.')
  }

  if (loading) return <PageLoader label="Loading…" />

  return (
    <div className="settings-page">
      <div className="page-head">
        <BackLink />
        <h1>Referral codes</h1>
        <p>Length for newly issued invite codes (3–12).</p>
      </div>
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      <section className="settings-card">
        <form className="settings-form" onSubmit={(e) => void save(e)}>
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
            <Button type="button" size="sm" variant="ghost" onClick={() => navigate('/settings')}>
              Back
            </Button>
            <Button type="submit" size="sm" loading={busy}>
              Save
            </Button>
          </div>
        </form>
      </section>
    </div>
  )
}
