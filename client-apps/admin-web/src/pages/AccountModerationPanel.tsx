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

type BanInfo = {
  reason: string
  permanent: boolean
  until?: string
  creator_username?: string
  created_at?: string
}

type RestrictionsResp = {
  account_ban: BanInfo | null
  go_live_ban: BanInfo | null
  join_live_ban: BanInfo | null
}

function fmtWhen(iso?: string) {
  if (!iso) return '—'
  return new Date(iso).toLocaleString(undefined, {
    day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit',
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

function minutesOf(value: string, custom: string): number | null {
  if (value === 'custom') {
    const n = Number(custom.trim())
    if (!Number.isFinite(n) || n < 1 || !Number.isInteger(n)) return null
    return n
  }
  return Number(value)
}

function reasonText(pick: string, other: string) {
  return pick === 'Other' ? other.trim() || 'Other' : pick
}

type Props = {
  userId: string
  username: string
  banned: boolean
  state: number
  onChanged: () => void
}

/** Search page: account ban + streaming restrictions only. Devices stay under Devices. */
export function AccountModerationPanel({ userId, username, banned, state, onChanged }: Props) {
  const { can } = useAuth()
  const [data, setData] = useState<RestrictionsResp | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const [acctReason, setAcctReason] = useState(BAN_REASONS[0])
  const [acctOther, setAcctOther] = useState('')
  const [acctDur, setAcctDur] = useState('1440')
  const [acctCustom, setAcctCustom] = useState('')

  const [liveReason, setLiveReason] = useState(BAN_REASONS[5])
  const [liveOther, setLiveOther] = useState('')
  const [liveDur, setLiveDur] = useState('1440')
  const [liveCustom, setLiveCustom] = useState('')
  const [blockGoLive, setBlockGoLive] = useState(true)
  const [blockJoin, setBlockJoin] = useState(true)

  const reload = useCallback(async () => {
    setLoading(true)
    setError('')
    const r = await get<RestrictionsResp>(`/v1/admin/users/${userId}/restrictions`)
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setData(r.data)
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
      return
    }
    setOk(success)
    await reload()
    onChanged()
  }

  const accountBanned = !!(data?.account_ban || banned || state === 2)

  return (
    <Card>
      <header style={{ marginBottom: 12 }}>
        <h2 style={{ margin: 0, fontSize: 16 }}>Account &amp; streaming</h2>
        <p className="muted" style={{ margin: '4px 0 0', fontSize: 13 }}>
          Account ban signs them out now. Streaming blocks stop go-live and/or joining rooms. Device bans are only under the Devices tool.
        </p>
      </header>
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      {loading ? (
        <div style={{ display: 'flex', justifyContent: 'center', padding: 20 }}><Loader /></div>
      ) : (
        <>
          <section style={{ marginBottom: 22, paddingBottom: 18, borderBottom: '1px solid var(--line)' }}>
            <h3 style={{ margin: '0 0 8px', fontSize: 14 }}>1. Account ban</h3>
            <p className="muted" style={{ margin: '0 0 10px', fontSize: 12 }}>
              Blocks login for @{username}. Active sessions are ended immediately.
            </p>
            {data?.account_ban ? (
              <ActivePill ban={data.account_ban} />
            ) : (
              <p className="muted" style={{ margin: '0 0 10px', fontSize: 13 }}>Not account-banned.</p>
            )}
            {can('mod.ban_user') ? (
              accountBanned ? (
                <Button size="sm" variant="secondary" loading={busy} onClick={() => void act(() => post(`/v1/admin/users/${userId}/unban`, { kind: 'account' }), 'Account unbanned.')}>
                  Unban account
                </Button>
              ) : (
                <BanForm
                  reasonPick={acctReason} setReasonPick={setAcctReason}
                  reasonOther={acctOther} setReasonOther={setAcctOther}
                  duration={acctDur} setDuration={setAcctDur}
                  custom={acctCustom} setCustom={setAcctCustom}
                  busy={busy}
                  label="Ban account"
                  onSubmit={() => {
                    const minutes = minutesOf(acctDur, acctCustom)
                    if (minutes == null) { setError('Enter a valid account ban duration.'); return }
                    void act(
                      () => post(`/v1/admin/users/${userId}/ban`, {
                        kind: 'account',
                        reason: reasonText(acctReason, acctOther),
                        duration_minutes: minutes,
                        permanent: minutes === 0,
                      }),
                      minutes === 0 ? 'Account permanently banned.' : `Account banned for ${minutes} minutes.`,
                    )
                  }}
                />
              )
            ) : null}
          </section>

          <section style={{ marginBottom: 12 }}>
            <h3 style={{ margin: '0 0 8px', fontSize: 14 }}>2. Streaming block</h3>
            <p className="muted" style={{ margin: '0 0 10px', fontSize: 12 }}>
              Separate from account ban. Choose go-live, joining rooms, or both.
            </p>
            <div style={{ display: 'grid', gap: 8, marginBottom: 12 }}>
              <LiveStatus
                title="Go live"
                ban={data?.go_live_ban || null}
                canClear={can('mod.ban_user')}
                busy={busy}
                onClear={() => void act(() => post(`/v1/admin/users/${userId}/unban`, { kind: 'go_live' }), 'Go-live restriction removed.')}
              />
              <LiveStatus
                title="Join lives"
                ban={data?.join_live_ban || null}
                canClear={can('mod.ban_user')}
                busy={busy}
                onClear={() => void act(() => post(`/v1/admin/users/${userId}/unban`, { kind: 'join_live' }), 'Join-live restriction removed.')}
              />
            </div>
            {can('mod.ban_user') ? (
              <div className="form-grid" style={{ maxWidth: 440 }}>
                <label className="field-label" style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                  <input type="checkbox" checked={blockGoLive} onChange={(e) => setBlockGoLive(e.target.checked)} />
                  Block going live
                </label>
                <label className="field-label" style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                  <input type="checkbox" checked={blockJoin} onChange={(e) => setBlockJoin(e.target.checked)} />
                  Block joining other lives
                </label>
                <BanForm
                  reasonPick={liveReason} setReasonPick={setLiveReason}
                  reasonOther={liveOther} setReasonOther={setLiveOther}
                  duration={liveDur} setDuration={setLiveDur}
                  custom={liveCustom} setCustom={setLiveCustom}
                  busy={busy}
                  label="Apply streaming block"
                  disabled={!blockGoLive && !blockJoin}
                  onSubmit={() => {
                    if (!blockGoLive && !blockJoin) { setError('Pick go-live and/or join.'); return }
                    const minutes = minutesOf(liveDur, liveCustom)
                    if (minutes == null) { setError('Enter a valid streaming block duration.'); return }
                    const body = {
                      reason: reasonText(liveReason, liveOther),
                      duration_minutes: minutes,
                      permanent: minutes === 0,
                    }
                    void (async () => {
                      setBusy(true)
                      setError('')
                      setOk('')
                      const jobs: Array<Promise<{ ok: boolean; message: string }>> = []
                      if (blockGoLive) jobs.push(post(`/v1/admin/users/${userId}/ban`, { ...body, kind: 'go_live' }))
                      if (blockJoin) jobs.push(post(`/v1/admin/users/${userId}/ban`, { ...body, kind: 'join_live' }))
                      const results = await Promise.all(jobs)
                      setBusy(false)
                      const fail = results.find((x) => !x.ok)
                      if (fail) {
                        setError(fail.message)
                        return
                      }
                      setOk('Streaming block applied.')
                      await reload()
                      onChanged()
                    })()
                  }}
                />
              </div>
            ) : null}
          </section>

          <div style={{ marginTop: 8 }}>
            <Link to={`/accounts/${userId}/devices`}>
              <Button size="sm" variant="ghost">Open Devices for device bans →</Button>
            </Link>
            {' '}
            <Link to="/restrictions">
              <Button size="sm" variant="ghost">All restrictions</Button>
            </Link>
          </div>
        </>
      )}
    </Card>
  )
}

function ActivePill({ ban }: { ban: BanInfo }) {
  return (
    <div style={{ marginBottom: 10, padding: '10px 12px', borderRadius: 10, background: 'var(--surface)', border: '1px solid var(--line)' }}>
      <strong>
        Active{' '}
        <span className={`status-pill ${ban.permanent ? 'off' : 'warn'}`}>{remaining(ban.until, ban.permanent)}</span>
      </strong>
      <div className="muted" style={{ fontSize: 12, marginTop: 4 }}>
        {ban.reason || 'No reason'}
        {ban.creator_username ? ` · by @${ban.creator_username}` : ''}
        {!ban.permanent && ban.until ? ` · ends ${fmtWhen(ban.until)}` : ''}
      </div>
    </div>
  )
}

function LiveStatus({
  title, ban, canClear, busy, onClear,
}: {
  title: string
  ban: BanInfo | null
  canClear: boolean
  busy: boolean
  onClear: () => void
}) {
  return (
    <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, alignItems: 'center', padding: '8px 10px', borderRadius: 10, border: '1px solid var(--line)' }}>
      <div>
        <strong>{title}</strong>
        <div className="muted" style={{ fontSize: 12 }}>
          {ban ? `${ban.reason || 'Restricted'} · ${remaining(ban.until, ban.permanent)}` : 'Allowed'}
        </div>
      </div>
      {ban && canClear ? (
        <Button size="sm" variant="secondary" loading={busy} onClick={onClear}>Clear</Button>
      ) : (
        <span className={`status-pill ${ban ? 'warn' : 'on'}`}>{ban ? 'Blocked' : 'OK'}</span>
      )}
    </div>
  )
}

function BanForm(props: {
  reasonPick: string
  setReasonPick: (v: string) => void
  reasonOther: string
  setReasonOther: (v: string) => void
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
        <select className="accounts-search-input" value={props.reasonPick} onChange={(e) => props.setReasonPick(e.target.value)} style={{ marginTop: 6 }}>
          {BAN_REASONS.map((r) => <option key={r} value={r}>{r}</option>)}
        </select>
      </label>
      {props.reasonPick === 'Other' ? (
        <Field label="Explain" value={props.reasonOther} onChange={(e) => props.setReasonOther(e.target.value)} />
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
