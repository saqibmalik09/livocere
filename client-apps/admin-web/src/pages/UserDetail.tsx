import { useEffect, useState, type CSSProperties, type FormEvent } from 'react'
import { Link, useParams } from 'react-router-dom'
import { get, post } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { useCountries, type Country } from './PaymentMethods'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { FACE_STATUS, facesApi, faceStatusLabel, type FaceIdentity } from '../lib/faces'

const selectStyle: CSSProperties = {
  height: 'var(--field-h)',
  width: '100%',
  borderRadius: 'var(--radius-sm)',
  border: '1px solid var(--line)',
  padding: '0 12px',
  background: 'var(--surface)',
  color: 'var(--ink)',
  fontSize: 14,
}

type Detail = {
  id: string
  username: string
  full_name: string
  avatar_url: string
  email: string
  email_verified: boolean
  bio: string
  status: string
  location: string
  birthday?: string
  gender: number
  /** 0 = never set. */
  country_id: number
  iso2: string
  country: string
  coins: number
  diamonds: number
  beans: number
  follower_count: number
  following_count: number
  profile_views: number
  password_login_active?: boolean
  created_at: string
  roles: { role_slug: string; role_name: string; scope_type: number }[]
  referral_codes: { code: string; role_id: number }[]
  referred_by?: string
}

export function UserDetailPage() {
  const { id } = useParams()
  const { mediaBase, can } = useAuth()
  const [data, setData] = useState<Detail | null>(null)
  const [error, setError] = useState('')
  const [passNext, setPassNext] = useState('')
  const [passConfirm, setPassConfirm] = useState('')
  const [passBusy, setPassBusy] = useState(false)
  const [passOk, setPassOk] = useState('')
  const [passErr, setPassErr] = useState('')
  const [countryId, setCountryId] = useState(0)
  const [countryBusy, setCountryBusy] = useState(false)
  const [countryOk, setCountryOk] = useState('')
  const [countryErr, setCountryErr] = useState('')
  const countries = useCountries()

  const load = async () => {
    if (!id) return
    const r = await get<Detail>(`/v1/admin/users/${id}`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setData(r.data)
  }

  useEffect(() => {
    let cancelled = false
    ;(async () => {
      if (!id) return
      const r = await get<Detail>(`/v1/admin/users/${id}`)
      if (cancelled) return
      if (!r.ok) {
        setError(r.message)
        return
      }
      setData(r.data)
    })()
    return () => {
      cancelled = true
    }
  }, [id])

  useEffect(() => {
    if (data) setCountryId(data.country_id || 0)
  }, [data])

  async function savePassword(e: FormEvent) {
    e.preventDefault()
    if (!data || !can('admin.manage_users')) return
    setPassBusy(true)
    setPassErr('')
    setPassOk('')
    const r = await post(`/v1/admin/users/${data.id}/password`, {
      new_password: passNext,
      confirm_password: passConfirm,
    })
    setPassBusy(false)
    if (!r.ok) {
      setPassErr(r.message)
      return
    }
    setPassNext('')
    setPassConfirm('')
    setPassOk(data.password_login_active ? 'Password changed. Sessions signed out.' : 'Password set.')
    await load()
  }

  async function saveCountry(e: FormEvent) {
    e.preventDefault()
    if (!data || !can('admin.manage_users')) return
    setCountryBusy(true)
    setCountryErr('')
    setCountryOk('')
    const r = await post(`/v1/admin/users/${data.id}/country`, { country_id: countryId })
    setCountryBusy(false)
    if (!r.ok) {
      setCountryErr(r.message)
      return
    }
    setCountryOk('Country updated.')
    await load()
  }

  if (!data && !error) return <PageLoader label="Loading profile…" />
  if (error) {
    return (
      <div>
        <div className="err-banner">{error}</div>
        <Button variant="secondary" style={{ marginTop: 12 }} onClick={() => history.back()}>
          Back
        </Button>
      </div>
    )
  }
  if (!data) return null

  const face = mediaUrl(mediaBase, data.avatar_url)
  const canPerms = can('admin.manage_permissions')
  const canLedger = can('finance.view_ledger')
  const canRecharge = can('finance.manage_recharge')

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <div style={{ display: 'flex', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
        <Link to="/users" className="muted" style={{ fontWeight: 600 }}>
          ← Users
        </Link>
      </div>

      <Card>
        <div style={{ display: 'flex', gap: 18, flexWrap: 'wrap', alignItems: 'center' }}>
          {face ? (
            <img className="thumb-lg" src={face} alt="" />
          ) : (
            <div className="thumb-lg" style={{ display: 'grid', placeItems: 'center', fontSize: 32, fontWeight: 800 }}>
              {(data.full_name || data.username).slice(0, 1).toUpperCase()}
            </div>
          )}
          <div style={{ minWidth: 0 }}>
            <h1 style={{ margin: 0, fontSize: 22 }}>{data.full_name || data.username}</h1>
            <div className="muted">@{data.username}</div>
            <div className="chip-row">
              {(data.roles || []).map((r) => (
                <span key={r.role_slug} className="chip">
                  {r.role_name}
                </span>
              ))}
            </div>
          </div>
        </div>
      </Card>

      {canPerms || canLedger || canRecharge ? (
        <div className="settings-hub">
          {canPerms ? (
            <Link to={`/users/${id}/permissions`} className="settings-hub-card">
              <strong>Permissions &amp; roles</strong>
              <span>Roles this account holds and per-user permission overrides.</span>
              <em>Open →</em>
            </Link>
          ) : null}
          {canLedger ? (
            <Link to={`/users/${id}/ledger`} className="settings-hub-card">
              <strong>Ledger</strong>
              <span>Every coin, diamond and bean — where it was added and where it was cut.</span>
              <em>Open →</em>
            </Link>
          ) : null}
          {canRecharge ? (
            <Link to={`/recharge?user_id=${id}`} className="settings-hub-card">
              <strong>Recharge requests</strong>
              <span>Coin top-up requests from this user — pending and approved.</span>
              <em>Open →</em>
            </Link>
          ) : null}
        </div>
      ) : null}

      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))', gap: 12 }}>
        <Stat label="Coins" value={data.coins.toLocaleString()} />
        <Stat label="Diamonds" value={data.diamonds.toLocaleString()} />
        <Stat label="Beans" value={data.beans.toLocaleString()} />
        <Stat label="Followers" value={String(data.follower_count)} />
        <Stat label="Following" value={String(data.following_count)} />
        <Stat label="Profile views" value={String(data.profile_views)} />
      </div>

      <Card title="Account">
        <dl style={{ display: 'grid', gridTemplateColumns: '140px 1fr', gap: '10px 16px', margin: 0, fontSize: 14 }}>
          <dt className="muted">Email</dt>
          <dd style={{ margin: 0 }}>
            {data.email || '—'} {data.email_verified ? <span className="status-pill on">verified</span> : null}
          </dd>
          <dt className="muted">Status</dt>
          <dd style={{ margin: 0 }}>{data.status || '—'}</dd>
          <dt className="muted">Location</dt>
          <dd style={{ margin: 0 }}>{data.location || '—'}</dd>
          <dt className="muted">Country</dt>
          <dd style={{ margin: 0 }}>{data.country ? `${data.country} (${data.iso2})` : '—'}</dd>
          <dt className="muted">Birthday</dt>
          <dd style={{ margin: 0 }}>{data.birthday || '—'}</dd>
          <dt className="muted">Bio</dt>
          <dd style={{ margin: 0 }}>{data.bio || '—'}</dd>
          <dt className="muted">Joined</dt>
          <dd style={{ margin: 0 }}>{new Date(data.created_at).toLocaleString()}</dd>
          <dt className="muted">Login password</dt>
          <dd style={{ margin: 0 }}>
            {data.password_login_active ? (
              <span className="status-pill on">Set (hidden)</span>
            ) : (
              <span className="status-pill off">Not set</span>
            )}
          </dd>
          <dt className="muted">Current roles</dt>
          <dd style={{ margin: 0 }}>
            {(data.roles || []).length ? (
              <div className="chip-row" style={{ margin: 0 }}>
                {data.roles.map((r) => (
                  <span key={`${r.role_slug}-${r.scope_type}`} className="chip">
                    {r.role_name || r.role_slug}
                  </span>
                ))}
              </div>
            ) : (
              '—'
            )}
          </dd>
          <dt className="muted">Referred by</dt>
          <dd style={{ margin: 0 }}>
            {data.referred_by ? (
              <Link to={`/users/${data.referred_by}`}>#{data.referred_by}</Link>
            ) : (
              '—'
            )}
          </dd>
        </dl>
      </Card>

      {can('admin.manage_users') ? (
        <Card title={data.password_login_active ? 'Change password' : 'Set password'}>
          {passOk ? <div className="ok-banner">{passOk}</div> : null}
          {passErr ? <div className="err-banner">{passErr}</div> : null}
          <p className="muted" style={{ marginTop: 0, fontSize: 13 }}>
            Passwords are hashed — the current value can never be shown. Saving signs this user out of every device.
          </p>
          <form onSubmit={(e) => void savePassword(e)} style={{ display: 'flex', flexDirection: 'column', gap: 12, maxWidth: 420 }}>
            <Field
              label={data.password_login_active ? 'New password' : 'Password'}
              type="password"
              autoComplete="new-password"
              value={passNext}
              onChange={(e) => setPassNext(e.target.value)}
              hint="8–128 characters"
              required
              minLength={8}
              maxLength={128}
            />
            <Field
              label="Confirm password"
              type="password"
              autoComplete="new-password"
              value={passConfirm}
              onChange={(e) => setPassConfirm(e.target.value)}
              required
              minLength={8}
              maxLength={128}
            />
            <Button type="submit" size="sm" loading={passBusy} disabled={passNext.length < 8 || passNext !== passConfirm}>
              {data.password_login_active ? 'Change password' : 'Set password'}
            </Button>
          </form>
        </Card>
      ) : null}

      {can('admin.manage_users') ? (
        <Card title="Change country">
          {countryOk ? <div className="ok-banner">{countryOk}</div> : null}
          {countryErr ? <div className="err-banner">{countryErr}</div> : null}
          <p className="muted" style={{ marginTop: 0, fontSize: 13 }}>
            Sets the region this account shows and is geo-checked against.
          </p>
          <form
            onSubmit={(e) => void saveCountry(e)}
            style={{ display: 'flex', flexDirection: 'column', gap: 12, maxWidth: 420 }}
          >
            <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Country</span>
              <select value={countryId || ''} onChange={(e) => setCountryId(Number(e.target.value) || 0)} style={selectStyle}>
                <option value="">Not set</option>
                {countries.map((c: Country) => (
                  <option key={c.id} value={c.id}>
                    {c.name} ({c.iso2})
                  </option>
                ))}
              </select>
            </label>
            <Button type="submit" size="sm" loading={countryBusy} disabled={countryId === (data.country_id || 0)}>
              Save
            </Button>
          </form>
        </Card>
      ) : null}

      {can('faces.verify_manual') ? <FaceVerifyCard userId={data.id} /> : null}

      <Card title="Referral codes">
        {(data.referral_codes || []).length === 0 ? (
          <p className="muted" style={{ margin: 0 }}>
            No referral codes for this account yet.
          </p>
        ) : (
          <div className="chip-row">
            {data.referral_codes.map((c) => (
              <span key={c.code} className="chip" style={{ fontFamily: 'ui-monospace, monospace', letterSpacing: 1 }}>
                {c.code}
              </span>
            ))}
          </div>
        )}
      </Card>
    </div>
  )
}

/**
 * Administrator-only override: mark a user face-verified without asking
 * them to submit a selfie. Gated on `faces.verify_manual` server-side; the
 * permission has no role grants in SQL so only role 10 (administrator) holds
 * it via authz.expandPlatformAdministrator — a mod or support agent will not
 * see this card. Used when the face flow is unavailable to the user (KYC on
 * paper, verified offline, etc.). The server writes a sentinel identity row
 * with model_version = 'manual' and NULL embedding so the user never shows
 * up in 1:N duplicate search.
 */
function FaceVerifyCard({ userId }: { userId: string }) {
  const [identity, setIdentity] = useState<FaceIdentity | null>(null)
  const [state, setState] = useState<'loading' | 'ready'>('loading')
  const [busy, setBusy] = useState(false)
  const [ok, setOk] = useState('')
  const [err, setErr] = useState('')

  const load = async () => {
    const r = await facesApi.detail(userId)
    if (r.ok) {
      setIdentity(r.data.identity)
    } else {
      // 404 "no_face" = the account never submitted — treat as not verified.
      setIdentity(null)
    }
    setState('ready')
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [userId])

  const verified = identity?.status === FACE_STATUS.verified
  const statusLabel = identity ? faceStatusLabel[identity.status] || `Status ${identity.status}` : 'Not verified'
  const isManual = identity?.model_version === 'manual'

  async function verifyManually() {
    if (busy) return
    if (!confirm('Mark this user as face-verified without a selfie? This is an administrator override and will be recorded against your account.')) {
      return
    }
    setBusy(true)
    setErr('')
    setOk('')
    const r = await facesApi.verifyManual(userId)
    setBusy(false)
    if (!r.ok) {
      setErr(r.message)
      return
    }
    setIdentity(r.data)
    setOk('Face marked as verified manually.')
  }

  return (
    <Card title="Face verification">
      {ok ? <div className="ok-banner">{ok}</div> : null}
      {err ? <div className="err-banner">{err}</div> : null}
      <p className="muted" style={{ marginTop: 0, fontSize: 13 }}>
        Administrator override — verify this account without asking the user to submit a selfie. The sentinel identity row
        stays out of duplicate-detection search. Idempotent: re-running just refreshes which administrator approved it.
      </p>
      {state === 'loading' ? (
        <div className="muted" style={{ fontSize: 13 }}>Loading face status…</div>
      ) : (
        <div style={{ display: 'flex', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
          <span className={`status-pill ${verified ? 'on' : 'warn'}`}>{statusLabel}</span>
          {isManual ? <span className="status-pill" style={{ fontSize: 11 }}>manual</span> : null}
          <Button size="sm" loading={busy} onClick={() => void verifyManually()} disabled={verified}>
            {verified ? 'Already verified' : 'Mark verified manually'}
          </Button>
        </div>
      )}
    </Card>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div
      style={{
        background: 'var(--surface)',
        border: '1px solid var(--line)',
        borderRadius: 'var(--radius)',
        padding: '14px 16px',
        boxShadow: 'var(--shadow)',
      }}
    >
      <div style={{ fontSize: 11, fontWeight: 700, color: 'var(--muted)', textTransform: 'uppercase' }}>{label}</div>
      <div style={{ marginTop: 6, fontSize: 18, fontWeight: 800 }}>{value}</div>
    </div>
  )
}
