import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { get, post } from '../lib/api'
import { useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'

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

const REASONS = [
  'Spam',
  'Harassment',
  'Threats or abusive behavior',
  'Impersonation',
  'Fraud or suspicious activity',
  'Live-stream disruption',
  'Repeated policy violations',
  'Other',
]

type BanInfo = {
  reason: string
  permanent: boolean
  until?: string
  creator_username?: string
}

type RestrictionsResp = {
  account_ban: BanInfo | null
  go_live_ban: BanInfo | null
  join_live_ban: BanInfo | null
}

type Props = {
  userId: string
  username: string
  banned: boolean
  state: number
  onChanged: () => void
}

function minutesOf(value: string, custom: string): number | null {
  if (value === 'custom') {
    const n = Number(custom.trim())
    if (!Number.isFinite(n) || n < 1 || !Number.isInteger(n)) return null
    return n
  }
  return Number(value)
}

function reasonOf(pick: string, other: string) {
  return pick === 'Other' ? other.trim() || 'Other' : pick
}

function statusLabel(ban: BanInfo | null | undefined, fallbackBanned?: boolean) {
  if (ban) {
    if (ban.permanent || !ban.until) return 'Banned · permanent'
    const ms = new Date(ban.until).getTime() - Date.now()
    if (ms <= 0) return 'Expired'
    const m = Math.ceil(ms / 60_000)
    if (m < 60) return `Banned · ${m}m left`
    const h = Math.floor(m / 60)
    if (h < 48) return `Banned · ${h}h left`
    return `Banned · ${Math.floor(h / 24)}d left`
  }
  if (fallbackBanned) return 'Banned'
  return 'Not banned'
}

/** Compact moderation actions: account, streaming, devices. */
export function AccountModerationPanel({ userId, username, banned, state, onChanged }: Props) {
  const { can } = useAuth()
  const [info, setInfo] = useState<RestrictionsResp | null>(null)
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const [reason, setReason] = useState(REASONS[0])
  const [other, setOther] = useState('')
  const [duration, setDuration] = useState('1440')
  const [custom, setCustom] = useState('')
  const [goLive, setGoLive] = useState(true)
  const [joinLive, setJoinLive] = useState(true)

  const reload = useCallback(async () => {
    const r = await get<RestrictionsResp>(`/v1/admin/users/${userId}/restrictions`)
    if (r.ok) setInfo(r.data)
  }, [userId])

  useEffect(() => {
    void reload()
  }, [reload])

  const run = async (key: string, fn: () => Promise<{ ok: boolean; message: string }>, success: string) => {
    setBusy(key)
    setError('')
    setOk('')
    const r = await fn()
    setBusy('')
    if (!r.ok) {
      setError(r.message || 'Action failed.')
      return
    }
    setOk(success)
    await reload()
    onChanged()
  }

  const accountOn = !!(info?.account_ban || banned || state === 2)
  const canBan = can('mod.ban_user')

  return (
    <div style={{ display: 'grid', gap: 14 }}>
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <Card>
        <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, alignItems: 'flex-start', marginBottom: 12 }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 15 }}>Account ban</h2>
            <p className="muted" style={{ margin: '4px 0 0', fontSize: 12 }}>
              Signs @{username} out now. Blocks login until unbanned.
            </p>
          </div>
          <span className={`status-pill ${accountOn ? 'off' : 'on'}`}>
            {statusLabel(info?.account_ban, accountOn)}
          </span>
        </div>
        {canBan ? (
          accountOn ? (
            <Button
              size="sm"
              variant="secondary"
              loading={busy === 'unban-account'}
              onClick={() => void run('unban-account', () => post(`/v1/admin/users/${userId}/unban`, { kind: 'account' }), 'Account unbanned.')}
            >
              Unban account
            </Button>
          ) : (
            <ActionForm
              reason={reason} setReason={setReason}
              other={other} setOther={setOther}
              duration={duration} setDuration={setDuration}
              custom={custom} setCustom={setCustom}
              busy={busy === 'ban-account'}
              label="Ban account"
              onSubmit={() => {
                const minutes = minutesOf(duration, custom)
                if (minutes == null) { setError('Enter a valid duration.'); return }
                void run(
                  'ban-account',
                  () => post(`/v1/admin/users/${userId}/ban`, {
                    kind: 'account',
                    reason: reasonOf(reason, other),
                    duration_minutes: minutes,
                    permanent: minutes === 0,
                  }),
                  minutes === 0 ? 'Account banned permanently.' : `Account banned for ${minutes} minutes.`,
                )
              }}
            />
          )
        ) : null}
      </Card>

      <Card>
        <div style={{ marginBottom: 12 }}>
          <h2 style={{ margin: 0, fontSize: 15 }}>Streaming block</h2>
          <p className="muted" style={{ margin: '4px 0 0', fontSize: 12 }}>
            Does not sign them out. Stops go-live and/or joining rooms.
          </p>
        </div>
        <div style={{ display: 'grid', gap: 8, marginBottom: 12 }}>
          <Row
            title="Go live"
            ban={info?.go_live_ban}
            canClear={canBan}
            busy={busy === 'clear-golive'}
            onClear={() => void run('clear-golive', () => post(`/v1/admin/users/${userId}/unban`, { kind: 'go_live' }), 'Go-live allowed again.')}
          />
          <Row
            title="Join lives"
            ban={info?.join_live_ban}
            canClear={canBan}
            busy={busy === 'clear-join'}
            onClear={() => void run('clear-join', () => post(`/v1/admin/users/${userId}/unban`, { kind: 'join_live' }), 'Joining lives allowed again.')}
          />
        </div>
        {canBan ? (
          <>
            <div style={{ display: 'flex', gap: 16, flexWrap: 'wrap', marginBottom: 10 }}>
              <label className="field-label" style={{ display: 'flex', gap: 8, alignItems: 'center', margin: 0 }}>
                <input type="checkbox" checked={goLive} onChange={(e) => setGoLive(e.target.checked)} />
                Block go live
              </label>
              <label className="field-label" style={{ display: 'flex', gap: 8, alignItems: 'center', margin: 0 }}>
                <input type="checkbox" checked={joinLive} onChange={(e) => setJoinLive(e.target.checked)} />
                Block join lives
              </label>
            </div>
            <ActionForm
              reason={reason} setReason={setReason}
              other={other} setOther={setOther}
              duration={duration} setDuration={setDuration}
              custom={custom} setCustom={setCustom}
              busy={busy === 'ban-stream'}
              label="Apply streaming block"
              disabled={!goLive && !joinLive}
              onSubmit={() => {
                if (!goLive && !joinLive) { setError('Pick at least one streaming option.'); return }
                const minutes = minutesOf(duration, custom)
                if (minutes == null) { setError('Enter a valid duration.'); return }
                const body = {
                  reason: reasonOf(reason, other),
                  duration_minutes: minutes,
                  permanent: minutes === 0,
                }
                void (async () => {
                  setBusy('ban-stream')
                  setError('')
                  setOk('')
                  const jobs: Array<Promise<{ ok: boolean; message: string }>> = []
                  if (goLive) jobs.push(post(`/v1/admin/users/${userId}/ban`, { ...body, kind: 'go_live' }))
                  if (joinLive) jobs.push(post(`/v1/admin/users/${userId}/ban`, { ...body, kind: 'join_live' }))
                  const results = await Promise.all(jobs)
                  setBusy('')
                  const fail = results.find((x) => !x.ok)
                  if (fail) {
                    setError(fail.message)
                    await reload()
                    return
                  }
                  setOk('Streaming block applied.')
                  await reload()
                  onChanged()
                })()
              }}
            />
          </>
        ) : null}
      </Card>

      <Card>
        <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, alignItems: 'center' }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 15 }}>Device ban</h2>
            <p className="muted" style={{ margin: '4px 0 0', fontSize: 12 }}>
              Ban the phone/hardware. Separate from account ban.
            </p>
          </div>
          <Link to={`/accounts/${userId}/devices`}>
            <Button size="sm" variant="secondary">Open Devices</Button>
          </Link>
        </div>
      </Card>
    </div>
  )
}

function Row({
  title, ban, canClear, busy, onClear,
}: {
  title: string
  ban: BanInfo | null | undefined
  canClear: boolean
  busy: boolean
  onClear: () => void
}) {
  const on = !!ban
  return (
    <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, alignItems: 'center', padding: '8px 10px', borderRadius: 10, border: '1px solid var(--line)' }}>
      <div>
        <strong style={{ fontSize: 13 }}>{title}</strong>
        <div className="muted" style={{ fontSize: 12 }}>{statusLabel(ban || null)}</div>
      </div>
      {on && canClear ? (
        <Button size="sm" variant="secondary" loading={busy} onClick={onClear}>Clear</Button>
      ) : (
        <span className={`status-pill ${on ? 'warn' : 'on'}`}>{on ? 'Blocked' : 'OK'}</span>
      )}
    </div>
  )
}

function ActionForm(props: {
  reason: string
  setReason: (v: string) => void
  other: string
  setOther: (v: string) => void
  duration: string
  setDuration: (v: string) => void
  custom: string
  setCustom: (v: string) => void
  busy: boolean
  label: string
  disabled?: boolean
  onSubmit: () => void
}) {
  return (
    <div className="form-grid" style={{ maxWidth: 420 }}>
      <label className="field-label">
        Reason
        <select className="accounts-search-input" value={props.reason} onChange={(e) => props.setReason(e.target.value)} style={{ marginTop: 6 }}>
          {REASONS.map((r) => <option key={r} value={r}>{r}</option>)}
        </select>
      </label>
      {props.reason === 'Other' ? (
        <Field label="Explain" value={props.other} onChange={(e) => props.setOther(e.target.value)} />
      ) : null}
      <label className="field-label">
        Duration
        <select className="accounts-search-input" value={props.duration} onChange={(e) => props.setDuration(e.target.value)} style={{ marginTop: 6 }}>
          {BAN_DURATIONS.map((d) => <option key={d.label} value={String(d.minutes)}>{d.label}</option>)}
          <option value="custom">Custom minutes…</option>
        </select>
      </label>
      {props.duration === 'custom' ? (
        <Field label="Minutes" type="number" min={1} value={props.custom} onChange={(e) => props.setCustom(e.target.value)} />
      ) : null}
      <Button size="sm" variant="danger" loading={props.busy} disabled={props.disabled} onClick={props.onSubmit}>
        {props.label}
      </Button>
    </div>
  )
}
