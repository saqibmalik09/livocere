import { useEffect, useState, type FormEvent } from 'react'
import { get, post, putBytes } from '../lib/api'
import { mediaUrl, useAuth, type User } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field, TextArea } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

type Profile = {
  full_name?: string
  username?: string
  bio?: string
  avatar_url?: string
  location?: string
}

export function ProfilePage() {
  const { session, setUser, mediaBase, refreshMe } = useAuth()
  const [loading, setLoading] = useState(true)
  const [fullName, setFullName] = useState('')
  const [username, setUsername] = useState('')
  const [bio, setBio] = useState('')
  const [avatar, setAvatar] = useState('')
  const [saveBusy, setSaveBusy] = useState(false)
  const [userBusy, setUserBusy] = useState(false)
  const [passBusy, setPassBusy] = useState(false)
  const [avatarBusy, setAvatarBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  const [userHint, setUserHint] = useState('')
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')

  useEffect(() => {
    let cancelled = false
    ;(async () => {
      const r = await get<{ profile: Profile & User }>('/v1/profile/me')
      if (cancelled) return
      if (r.ok) {
        const p = r.data.profile
        setFullName(p.full_name || session?.user.full_name || '')
        setUsername(p.username || session?.user.username || '')
        setBio(p.bio || session?.user.bio || '')
        setAvatar(p.avatar_url || session?.user.avatar_url || '')
      } else if (session) {
        setFullName(session.user.full_name)
        setUsername(session.user.username)
        setBio(session.user.bio)
        setAvatar(session.user.avatar_url)
      }
      setLoading(false)
    })()
    return () => {
      cancelled = true
    }
  }, [session])

  async function saveProfile(e: FormEvent) {
    e.preventDefault()
    setNotice('')
    setError('')
    setSaveBusy(true)
    const r = await post<{ profile: Profile & User }>('/v1/profile/update', {
      full_name: fullName.trim(),
      bio: bio.trim(),
    })
    setSaveBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    const p = r.data.profile
    setUser({
      ...(session?.user as User),
      full_name: p.full_name || fullName,
      bio: p.bio || bio,
      avatar_url: p.avatar_url || avatar,
    })
    setNotice('Profile saved.')
  }

  async function saveUsername(e: FormEvent) {
    e.preventDefault()
    setNotice('')
    setError('')
    setUserHint('')
    const nextUser = username.trim().toLowerCase().replace(/^@/, '')
    if (nextUser === session?.user.username) {
      setUserHint('That is already your username.')
      return
    }
    setUserBusy(true)
    const r = await post<{ profile?: Profile & User; user?: User }>('/v1/profile/username', {
      username: nextUser,
    })
    setUserBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    await refreshMe()
    setUsername(nextUser)
    setNotice('Username updated.')
  }

  async function changePassword(e: FormEvent) {
    e.preventDefault()
    setNotice('')
    setError('')
    if (next !== confirm) {
      setError('New passwords do not match.')
      return
    }
    setPassBusy(true)
    const r = await post('/v1/auth/password/change', {
      current_password: current,
      new_password: next,
      confirm_password: confirm,
    })
    setPassBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setCurrent('')
    setNext('')
    setConfirm('')
    setNotice('Password changed.')
  }

  async function onAvatar(file: File | null) {
    if (!file) return
    setNotice('')
    setError('')
    setAvatarBusy(true)
    const r = await putBytes<{ profile?: { avatar_url?: string }; avatar_url?: string }>(
      '/v1/profile/avatar',
      file,
      file.type || 'image/jpeg',
    )
    setAvatarBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    const url = r.data.profile?.avatar_url || r.data.avatar_url || ''
    if (url) {
      setAvatar(url)
      if (session) setUser({ ...session.user, avatar_url: url })
    }
    setNotice('Photo updated.')
  }

  if (loading) return <PageLoader label="Loading profile…" />

  const face = mediaUrl(mediaBase, avatar)

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 18, maxWidth: 640 }}>
      <div>
        <h1 style={{ margin: 0, fontSize: 22, fontWeight: 800 }}>Profile</h1>
        <p style={{ margin: '6px 0 0', color: 'var(--muted)', fontSize: 14 }}>
          Changes apply to the same account used in the mobile apps.
        </p>
      </div>

      {notice ? (
        <Banner kind="ok">{notice}</Banner>
      ) : null}
      {error ? <Banner kind="err">{error}</Banner> : null}

      <Card title="Photo">
        <div style={{ display: 'flex', alignItems: 'center', gap: 16 }}>
          <div
            style={{
              width: 72,
              height: 72,
              borderRadius: '50%',
              background: 'var(--wash-deep)',
              overflow: 'hidden',
              flexShrink: 0,
              display: 'grid',
              placeItems: 'center',
              fontWeight: 700,
              color: 'var(--ink-soft)',
            }}
          >
            {face ? (
              <img src={face} alt="" width={72} height={72} style={{ objectFit: 'cover', width: 72, height: 72 }} loading="lazy" />
            ) : (
              (fullName || username || '?').slice(0, 1).toUpperCase()
            )}
          </div>
          <div>
            <label>
              <input
                type="file"
                accept="image/*"
                hidden
                disabled={avatarBusy}
                onChange={(e) => onAvatar(e.target.files?.[0] || null)}
              />
              <Button
                type="button"
                variant="secondary"
                size="sm"
                loading={avatarBusy}
                onClick={(e) => {
                  const input = (e.currentTarget.parentElement as HTMLElement)?.querySelector('input')
                  input?.click()
                }}
              >
                Choose photo
              </Button>
            </label>
            <div style={{ marginTop: 6, fontSize: 12, color: 'var(--muted)' }}>
              Square crop is applied on the server. Keep files small for a fast upload.
            </div>
          </div>
        </div>
      </Card>

      <Card title="Display">
        <form onSubmit={saveProfile} style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <Field label="Full name" value={fullName} onChange={(e) => setFullName(e.target.value)} maxLength={80} />
          <TextArea label="Bio" value={bio} onChange={(e) => setBio(e.target.value)} maxLength={280} />
          <div>
            <Button type="submit" loading={saveBusy}>
              Save profile
            </Button>
          </div>
        </form>
      </Card>

      <Card title="Username">
        <form onSubmit={saveUsername} style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <Field
            label="Username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            hint={userHint || 'Letters, numbers, dots and underscores. 3–24 characters.'}
          />
          <div>
            <Button type="submit" loading={userBusy}>
              Update username
            </Button>
          </div>
        </form>
      </Card>

      <Card title="Password">
        <form onSubmit={changePassword} style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <Field
            label="Current password"
            type="password"
            autoComplete="current-password"
            value={current}
            onChange={(e) => setCurrent(e.target.value)}
          />
          <Field
            label="New password"
            type="password"
            autoComplete="new-password"
            value={next}
            onChange={(e) => setNext(e.target.value)}
            hint="At least 8 characters."
          />
          <Field
            label="Confirm new password"
            type="password"
            autoComplete="new-password"
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
          />
          <div>
            <Button type="submit" loading={passBusy}>
              Change password
            </Button>
          </div>
        </form>
      </Card>
    </div>
  )
}

function Banner({ kind, children }: { kind: 'ok' | 'err'; children: string }) {
  return (
    <div
      role="status"
      style={{
        background: kind === 'ok' ? 'var(--accent-soft)' : 'var(--danger-soft)',
        color: kind === 'ok' ? 'var(--ok)' : 'var(--danger)',
        borderRadius: 'var(--radius-sm)',
        padding: '10px 12px',
        fontSize: 13,
        fontWeight: 600,
      }}
    >
      {children}
    </div>
  )
}
