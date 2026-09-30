import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { get, post } from '../lib/api'
import { useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { Loader } from '../ui/Loader'

export const BAN_DURATIONS: Array<{ label: string; minutes: number }> = [
  { label: '5 minutes', minutes: 5 },
  { label: '15 minutes', minutes: 15 },
  { label: '30 minutes', minutes: 30 },
  { label: '1 hour', minutes: 60 },
  { label: '6 hours', minutes: 360 },
  { label: '12 hours', minutes: 720 },
  { label: '24 hours', minutes: 1440 },
  { label: '7 days', minutes: 10080 },
  { label: '30 days', minutes: 43200 },
  { label: 'Permanent', minutes: 0 },
]

const BAN_REASONS = [
  'Spam',
  'Harassment',
  'Threats or abusive behavior',
  'Impersonation',
  'Fraud or suspicious activity',
  'Live-stream disruption',
  'Repeated policy violations',
  'Other',
]

type Device = {
  device_id: string
  platform: number
  model: string
  key_hash_prefix: string
  account_count: number
  banned: boolean
}

type BanInfo = {
  reason: string
  permanent: boolean
  until?: string
  creator_username?: string
  created_at: string
}

type HostBlock = {
  host_id: string
  host_username: string
  user_id: string
  username: string
  by_username: string
  until: string
}

type RestrictionsResp = {
  account_ban: BanInfo | null
  blocked_from_lives: HostBlock[]
  host_blocks_by_user: HostBlock[]
}

type ListResp<T> = { items: T[] }

const platformLabel = (p: number) => (['?', 'Android', 'iOS', 'Web'][p] ?? '?')

function fmtWhen(iso?: string) {
  if (!iso) return '—'
  return new Date(iso).toLocaleString(undefined, {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function remaining(until?: string, permanent?: boolean) {
  if (permanent || !until) return 'Permanent'
  const ms = new Date(until).getTime() - Date.now()
  if (ms <= 0) return 'Expired'
  const m = Math.ceil(ms / 60_000)
  if (m < 60) return `${m}m left`
  const h = Math.floor(m / 60)
  if (h < 48) return `${h}h left`
  return `${Math.floor(h / 24)}d left`
}

type Props = {
  userId: string
  username: string
  banned: boolean
  state: number
  onChanged: () => void
}

/**
 * Inline moderation for Search: account ban (timed + reason) and per-device
 * bans (timed + reason). Device bans block signup and login on that hardware.
 */
export function AccountModerationPanel({ userId, username, banned, state, onChanged }: Props) {
  const { can } = useAuth()
  const [restrictions, setRestrictions] = useState<RestrictionsResp | null>(null)
  const [devices, setDevices] = useState<Device[]>([])
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const [reasonPick, setReasonPick] = useState(BAN_REASONS[0])
  const [reasonOther, setReasonOther] = useState('')
  const [duration, setDuration] = useState('1440')
  const [customMin, setCustomMin] = useState('')

  const [deviceId, setDeviceId] = useState('')
  const [deviceReasonPick, setDeviceReasonPick] = useState(BAN_REASONS[4])
  const [deviceReasonOther, setDeviceReasonOther] = useState('')
  const [deviceDuration, setDeviceDuration] = useState('0')
  const [deviceCustomMin, setDeviceCustomMin] = useState('')

  const reload = useCallback(async () => {
    setLoading(true)
    setError('')
    const [r, d] = await Promise.all([
      get<RestrictionsResp>(`/v1/admin/users/${userId}/restrictions`),
      get<ListResp<Device>>(`/v1/admin/users/${userId}/devices`),
    ])
    setLoading(false)
    if (r.ok) setRestrictions(r.data)
    else setError(r.message)
    if (d.ok) setDevices(d.data.items || [])
  }, [userId])

  useEffect(() => {
    void reload()
  }, [reload])

  const act = async (fn: () => Promise<{ ok: boolean; message: string }>, success: string) => {
    setBusy(true)
    setError('')
    setOk('')
    const r = await fn()
    setBusy(false)
    if (!r.ok) {
      setError(r.message || 'Could not complete that action.')
      return false
    }
    setOk(success)
    await reload()
    onChanged()
    return true
  }

  const reasonText = (pick: string, other: string) =>
    pick === 'Other' ? other.trim() || 'Other' : pick

  const minutesOf = (value: string, custom: string): number | null => {
    if (value === 'custom') {
      const n = Number(custom.trim())
      if (!Number.isFinite(n) || n < 1 || !Number.isInteger(n)) return null
      return n
    }
    return Number(value)
  }

  const accountBanned = !!(restrictions?.account_ban || banned || state === 2)

  return (
    <Card>
      <header style={{ marginBottom: 12 }}>
        <h2 style={{ margin: 0, fontSize: 16 }}>Moderation</h2>
        <p className="muted" style={{ margin: '4px 0 0', fontSize: 13 }}>
          Account ban stops this login. Device ban stops every account on that phone from signing up or signing in.
        </p>
      </header>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      {loading ? (
        <div style={{ display: 'flex', justifyContent: 'center', padding: 20 }}>
          <Loader />
        </div>
      ) : (
        <>
          <section style={{ marginBottom: 20 }}>
            <h3 style={{ margin: '0 0 8px', fontSize: 14 }}>Account ban</h3>
            {restrictions?.account_ban ? (
              <div style={{ marginBottom: 10, padding: '10px 12px', borderRadius: 10, background: 'var(--surface)', border: '1px solid var(--line)' }}>
                <strong>
                  Active{' '}
                  <span className={`status-pill ${restrictions.account_ban.permanent ? 'off' : 'warn'}`}>
                    {remaining(restrictions.account_ban.until, restrictions.account_ban.permanent)}
                  </span>
                </strong>
                <div className="muted" style={{ fontSize: 12, marginTop: 4 }}>
                  {restrictions.account_ban.reason || 'No reason'}
                  {restrictions.account_ban.creator_username ? ` · by @${restrictions.account_ban.creator_username}` : ''}
                  {!restrictions.account_ban.permanent && restrictions.account_ban.until
                    ? ` · ends ${fmtWhen(restrictions.account_ban.until)}`
                    : ''}
                </div>
              </div>
            ) : (
              <p className="muted" style={{ margin: '0 0 10px', fontSize: 13 }}>@{username} is not account-banned.</p>
            )}

            {can('mod.ban_user') ? (
              accountBanned ? (
                <Button
                  size="sm"
                  variant="secondary"
                  loading={busy}
                  onClick={() => void act(() => post(`/v1/admin/users/${userId}/unban`, {}), 'Account unbanned.')}
                >
                  Unban account
                </Button>
              ) : (
                <div className="form-grid" style={{ maxWidth: 420 }}>
                  <label className="field-label">
                    Reason
                    <select className="accounts-search-input" value={reasonPick} onChange={(e) => setReasonPick(e.target.value)} style={{ marginTop: 6 }}>
                      {BAN_REASONS.map((r) => (
                        <option key={r} value={r}>{r}</option>
                      ))}
                    </select>
                  </label>
                  {reasonPick === 'Other' ? (
                    <Field label="Explain" value={reasonOther} onChange={(e) => setReasonOther(e.target.value)} placeholder="Short note" />
                  ) : null}
                  <label className="field-label">
                    Duration
                    <select className="accounts-search-input" value={duration} onChange={(e) => setDuration(e.target.value)} style={{ marginTop: 6 }}>
                      {BAN_DURATIONS.map((d) => (
                        <option key={d.label} value={String(d.minutes)}>{d.label}</option>
                      ))}
                      <option value="custom">Custom minutes…</option>
                    </select>
                  </label>
                  {duration === 'custom' ? (
                    <Field label="Minutes" type="number" min={1} value={customMin} onChange={(e) => setCustomMin(e.target.value)} />
                  ) : null}
                  <Button
                    size="sm"
                    variant="danger"
                    loading={busy}
                    onClick={() => {
                      const minutes = minutesOf(duration, customMin)
                      if (minutes == null) {
                        setError('Enter a valid duration in minutes.')
                        return
                      }
                      void act(
                        () =>
                          post(`/v1/admin/users/${userId}/ban`, {
                            reason: reasonText(reasonPick, reasonOther),
                            duration_minutes: minutes,
                            permanent: minutes === 0,
                          }),
                        minutes === 0 ? 'Account permanently banned.' : `Account banned for ${minutes} minutes.`,
                      )
                    }}
                  >
                    Ban account
                  </Button>
                </div>
              )
            ) : null}
          </section>

          <section style={{ marginBottom: 20 }}>
            <h3 style={{ margin: '0 0 8px', fontSize: 14 }}>Device bans</h3>
            <p className="muted" style={{ margin: '0 0 10px', fontSize: 12 }}>
              Banning a device blocks new signups and logins from it — not only this account.
            </p>
            {devices.length === 0 ? (
              <p className="muted" style={{ margin: 0 }}>No devices linked.</p>
            ) : (
              <div className="accounts-devices">
                {devices.map((d) => (
                  <div key={d.device_id} className="accounts-device">
                    <div>
                      <strong>
                        {platformLabel(d.platform)}
                        {d.model ? ` · ${d.model}` : ''}
                        {d.banned ? <span className="status-pill off" style={{ marginLeft: 8 }}>Banned</span> : null}
                      </strong>
                      <div className="muted">
                        {d.key_hash_prefix}… · {d.account_count} account{d.account_count === 1 ? '' : 's'}
                      </div>
                    </div>
                    <div className="accounts-device-btns">
                      {can('mod.ban_device') ? (
                        d.banned ? (
                          <Button
                            size="sm"
                            variant="secondary"
                            loading={busy}
                            onClick={() => void act(() => post(`/v1/admin/devices/${d.device_id}/unban`, {}), 'Device unbanned.')}
                          >
                            Unban device
                          </Button>
                        ) : (
                          <Button size="sm" variant="danger" onClick={() => setDeviceId(deviceId === d.device_id ? '' : d.device_id)}>
                            {deviceId === d.device_id ? 'Cancel' : 'Ban device'}
                          </Button>
                        )
                      ) : null}
                    </div>
                  </div>
                ))}
              </div>
            )}

            {deviceId && can('mod.ban_device') ? (
              <div className="form-grid" style={{ maxWidth: 420, marginTop: 12, paddingTop: 12, borderTop: '1px solid var(--line)' }}>
                <p className="muted" style={{ margin: 0, fontSize: 12 }}>
                  Ban device {devices.find((x) => x.device_id === deviceId)?.key_hash_prefix}…
                </p>
                <label className="field-label">
                  Reason
                  <select className="accounts-search-input" value={deviceReasonPick} onChange={(e) => setDeviceReasonPick(e.target.value)} style={{ marginTop: 6 }}>
                    {BAN_REASONS.map((r) => (
                      <option key={r} value={r}>{r}</option>
                    ))}
                  </select>
                </label>
                {deviceReasonPick === 'Other' ? (
                  <Field label="Explain" value={deviceReasonOther} onChange={(e) => setDeviceReasonOther(e.target.value)} />
                ) : null}
                <label className="field-label">
                  Duration
                  <select className="accounts-search-input" value={deviceDuration} onChange={(e) => setDeviceDuration(e.target.value)} style={{ marginTop: 6 }}>
                    {BAN_DURATIONS.map((d) => (
                      <option key={d.label} value={String(d.minutes)}>{d.label}</option>
                    ))}
                    <option value="custom">Custom minutes…</option>
                  </select>
                </label>
                {deviceDuration === 'custom' ? (
                  <Field label="Minutes" type="number" min={1} value={deviceCustomMin} onChange={(e) => setDeviceCustomMin(e.target.value)} />
                ) : null}
                <Button
                  size="sm"
                  variant="danger"
                  loading={busy}
                  onClick={() => {
                    const minutes = minutesOf(deviceDuration, deviceCustomMin)
                    if (minutes == null) {
                      setError('Enter a valid device ban duration.')
                      return
                    }
                    void act(
                      () =>
                        post(`/v1/admin/devices/${deviceId}/ban`, {
                          reason: reasonText(deviceReasonPick, deviceReasonOther),
                          duration_minutes: minutes,
                          permanent: minutes === 0,
                        }),
                      minutes === 0 ? 'Device permanently banned.' : `Device banned for ${minutes} minutes.`,
                    ).then((ok) => {
                      if (ok) setDeviceId('')
                    })
                  }}
                >
                  Confirm device ban
                </Button>
              </div>
            ) : null}
          </section>

          <section>
            <h3 style={{ margin: '0 0 8px', fontSize: 14 }}>Host live blocks</h3>
            {(restrictions?.blocked_from_lives || []).length === 0 && (restrictions?.host_blocks_by_user || []).length === 0 ? (
              <p className="muted" style={{ margin: 0 }}>None active for this account.</p>
            ) : (
              <div className="accounts-devices">
                {(restrictions?.blocked_from_lives || []).map((b) => (
                  <div key={`t-${b.host_id}:${b.user_id}`} className="accounts-device">
                    <div>
                      <strong>Blocked from @{b.host_username}'s lives · {remaining(b.until, false)}</strong>
                      <div className="muted">ends {fmtWhen(b.until)}</div>
                    </div>
                    {can('mod.ban_user') ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={busy}
                        onClick={() =>
                          void act(
                            () => post('/v1/admin/restrictions/host-blocks/clear', { host_id: b.host_id, user_id: b.user_id }),
                            'Host block cleared.',
                          )
                        }
                      >
                        Clear
                      </Button>
                    ) : null}
                  </div>
                ))}
                {(restrictions?.host_blocks_by_user || []).map((b) => (
                  <div key={`h-${b.host_id}:${b.user_id}`} className="accounts-device">
                    <div>
                      <strong>@{b.username} blocked from this host's lives · {remaining(b.until, false)}</strong>
                      <div className="muted">ends {fmtWhen(b.until)}</div>
                    </div>
                    {can('mod.ban_user') ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={busy}
                        onClick={() =>
                          void act(
                            () => post('/v1/admin/restrictions/host-blocks/clear', { host_id: b.host_id, user_id: b.user_id }),
                            'Host block cleared.',
                          )
                        }
                      >
                        Clear
                      </Button>
                    ) : null}
                  </div>
                ))}
              </div>
            )}
            <div style={{ marginTop: 10 }}>
              <Link to="/restrictions">
                <Button size="sm" variant="ghost">Open all restrictions</Button>
              </Link>
            </div>
          </section>
        </>
      )}
    </Card>
  )
}
