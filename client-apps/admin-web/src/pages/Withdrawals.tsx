import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { get, post, put } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field, TextArea } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

type Status = 'pending' | 'approved' | 'rejected' | 'all'

type Policy = { min_diamonds: number; max_diamonds: number; day_from: number; day_to: number; closed_message: string }
type Window = { open: boolean; day_from: number; day_to: number; today: number; message: string; next_open?: string }
type Stats = { pending: number; pending_diamonds: number; approved: number; rejected: number }
type SettingsResp = { policy: Policy; window: Window; stats: Stats }

type CountryGroup = { country_id: number; country: string; iso2: string; count: number; diamonds: number }

type WithdrawRow = {
  id: string
  user_id: string
  method_id: string
  method_name: string
  country_id: number
  country?: string
  iso2?: string
  account_title: string
  account_no: string
  diamonds: number
  status: 'pending' | 'approved' | 'rejected'
  note: string
  created_at_ms: number
  decided_at_ms?: number
  username: string
  full_name: string
  avatar_url?: string
}

const PAGE = 50

const STATUS_TABS: { key: Status; label: string }[] = [
  { key: 'pending', label: 'Pending' },
  { key: 'approved', label: 'Approved' },
  { key: 'rejected', label: 'Rejected' },
  { key: 'all', label: 'All' },
]

function fmtWhen(ms?: number): string {
  if (!ms) return '—'
  return new Date(ms).toLocaleString(undefined, { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' })
}

function ordinal(n: number): string {
  const r = n % 100
  if (r >= 11 && r <= 13) return `${n}th`
  switch (n % 10) {
    case 1:
      return `${n}st`
    case 2:
      return `${n}nd`
    case 3:
      return `${n}rd`
    default:
      return `${n}th`
  }
}

function flag(iso2?: string): string {
  if (!iso2 || iso2.length !== 2) return ''
  const a = iso2.toUpperCase()
  return String.fromCodePoint(0x1f1e6 + a.charCodeAt(0) - 65, 0x1f1e6 + a.charCodeAt(1) - 65)
}

/**
 * The payout desk. The policy (bounds and the month's window) lives at the
 * top; below it the queue, first as one row per country with how many
 * requests wait there, then a country's requests to approve or reject.
 */
export function WithdrawalsPage() {
  const [settings, setSettings] = useState<SettingsResp | null>(null)
  const [status, setStatus] = useState<Status>('pending')
  const [groups, setGroups] = useState<CountryGroup[]>([])
  const [groupsLoading, setGroupsLoading] = useState(true)
  const [country, setCountry] = useState<number>(-1)
  const [error, setError] = useState('')
  const [showPolicy, setShowPolicy] = useState(false)

  const loadSettings = useCallback(async () => {
    const r = await get<SettingsResp>('/v1/admin/withdrawals/settings')
    if (r.ok) setSettings(r.data)
    else setError(r.message)
  }, [])

  const loadGroups = useCallback(
    async (quiet: boolean) => {
      if (!quiet) setGroupsLoading(true)
      const r = await get<{ items: CountryGroup[] }>(`/v1/admin/withdrawals/countries?status=${status}`)
      setGroupsLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setError('')
      setGroups(r.data.items || [])
    },
    [status],
  )

  useEffect(() => {
    void loadSettings()
  }, [loadSettings])

  useEffect(() => {
    void loadGroups(false)
  }, [loadGroups])

  const totalCount = useMemo(() => groups.reduce((n, g) => n + g.count, 0), [groups])
  const totalDiamonds = useMemo(() => groups.reduce((n, g) => n + g.diamonds, 0), [groups])
  const selectedGroup = groups.find((g) => g.country_id === country) || null

  const onDecided = () => {
    void loadGroups(true)
    void loadSettings()
  }

  const stats = settings?.stats
  const win = settings?.window
  const pol = settings?.policy

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div className="page-head" style={{ display: 'flex', alignItems: 'flex-start', gap: 12, flexWrap: 'wrap' }}>
        <div style={{ flex: 1, minWidth: 240 }}>
          <h1>Withdrawals</h1>
          <p>Diamond payout requests, grouped by the country the user's account is in. Approve to pay; reject to return the diamonds.</p>
        </div>
        <div style={{ display: 'flex', gap: 8 }}>
          <Link to="/payment-methods" className="muted" style={{ alignSelf: 'center', fontSize: 13 }}>
            Payment methods →
          </Link>
          <Button size="sm" variant={showPolicy ? 'primary' : 'secondary'} onClick={() => setShowPolicy((v) => !v)}>
            Policy
          </Button>
          <Button size="sm" variant="secondary" onClick={() => { void loadGroups(true); void loadSettings() }}>
            Refresh
          </Button>
        </div>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}

      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))', gap: 12 }}>
        <Stat label="Pending" value={(stats?.pending ?? 0).toLocaleString()} />
        <Stat label="Pending diamonds" value={`💎 ${(stats?.pending_diamonds ?? 0).toLocaleString()}`} />
        <Stat label="Approved" value={(stats?.approved ?? 0).toLocaleString()} />
        <Stat label="Rejected" value={(stats?.rejected ?? 0).toLocaleString()} />
        <Stat
          label="Window"
          value={
            win
              ? win.open
                ? `Open · ${win.day_from === win.day_to ? ordinal(win.day_from) : `${ordinal(win.day_from)}–${ordinal(win.day_to)}`}`
                : `Closed · next ${win.next_open || '—'}`
              : '—'
          }
          tone={win ? (win.open ? 'ok' : 'warn') : undefined}
        />
        <Stat label="Bounds" value={pol ? `${pol.min_diamonds.toLocaleString()} – ${pol.max_diamonds.toLocaleString()} 💎` : '—'} />
      </div>

      {showPolicy && pol ? (
        <PolicyCard
          policy={pol}
          onSaved={(next) => {
            setSettings((old) => (old ? { ...old, policy: next.policy, window: next.window } : old))
            setShowPolicy(false)
          }}
        />
      ) : null}

      <div className="tabs" style={{ marginBottom: 0 }}>
        {STATUS_TABS.map((t) => (
          <button
            key={t.key}
            type="button"
            className={`tab${status === t.key ? ' is-active' : ''}`}
            onClick={() => {
              setStatus(t.key)
            }}
          >
            {t.label}
            {t.key === 'pending' && stats ? (
              <span className="muted" style={{ fontSize: 12 }}> {stats.pending}</span>
            ) : null}
          </button>
        ))}
      </div>

      <div
        style={{
          display: 'grid',
          gridTemplateColumns: country >= 0 ? 'minmax(240px, 320px) minmax(0, 1fr)' : 'minmax(0, 1fr)',
          gap: 14,
          alignItems: 'start',
        }}
      >
        <Card
          title="By country"
          actions={
            <span className="muted" style={{ fontSize: 12 }}>
              {totalCount.toLocaleString()} · 💎 {totalDiamonds.toLocaleString()}
            </span>
          }
        >
          {groupsLoading && groups.length === 0 ? (
            <PageLoader label="Loading…" />
          ) : groups.length === 0 ? (
            <p className="muted" style={{ margin: 0 }}>
              No {status === 'all' ? '' : status} requests.
            </p>
          ) : country >= 0 ? (
            <div className="role-list">
              <button
                type="button"
                className="role-row"
                onClick={() => setCountry(-1)}
                style={{ width: '100%', textAlign: 'left' }}
              >
                <div className="role-row-title">← All countries</div>
              </button>
              {groups.map((g) => (
                <button
                  key={g.country_id}
                  type="button"
                  className={`role-row${g.country_id === country ? ' is-active' : ''}`}
                  onClick={() => setCountry(g.country_id)}
                  style={{ display: 'flex', alignItems: 'center', gap: 10, width: '100%', textAlign: 'left' }}
                >
                  <span style={{ fontSize: 18 }}>{flag(g.iso2) || '🌐'}</span>
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <div className="role-row-title" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{g.country}</div>
                    <div className="role-row-meta">💎 {g.diamonds.toLocaleString()}</div>
                  </div>
                  <span className="chip">{g.count}</span>
                </button>
              ))}
            </div>
          ) : (
            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Country</th>
                    <th>Requests</th>
                    <th>Diamonds</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {groups.map((g) => (
                    <tr key={g.country_id} className="row-link" onClick={() => setCountry(g.country_id)}>
                      <td>
                        <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                          <span style={{ fontSize: 18 }}>{flag(g.iso2) || '🌐'}</span>
                          <strong>{g.country}</strong>
                          {g.iso2 ? <span className="muted" style={{ fontSize: 11 }}>{g.iso2}</span> : null}
                        </span>
                      </td>
                      <td>
                        <strong>{g.count.toLocaleString()}</strong>
                      </td>
                      <td>💎 {g.diamonds.toLocaleString()}</td>
                      <td style={{ textAlign: 'right' }}>
                        <span className="muted">Open →</span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        {country >= 0 ? (
          <RequestList
            key={`${status}:${country}`}
            status={status}
            countryId={country}
            title={selectedGroup ? `${flag(selectedGroup.iso2)} ${selectedGroup.country}` : 'Requests'}
            onDecided={onDecided}
            onClose={() => setCountry(-1)}
          />
        ) : null}
      </div>
    </div>
  )
}

function Stat({ label, value, tone }: { label: string; value: string; tone?: 'ok' | 'warn' }) {
  const color = tone === 'ok' ? 'var(--ok, #16a34a)' : tone === 'warn' ? '#d97706' : 'var(--ink)'
  return (
    <div style={{ background: 'var(--surface)', border: '1px solid var(--line)', borderRadius: 'var(--radius)', padding: '12px 14px', boxShadow: 'var(--shadow)' }}>
      <div style={{ fontSize: 11, fontWeight: 600, color: 'var(--muted)', textTransform: 'uppercase', letterSpacing: 0.04 }}>{label}</div>
      <div style={{ marginTop: 6, fontSize: 18, fontWeight: 800, color, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{value}</div>
    </div>
  )
}

function PolicyCard({ policy, onSaved }: { policy: Policy; onSaved: (r: { policy: Policy; window: Window }) => void }) {
  const [min, setMin] = useState(String(policy.min_diamonds))
  const [max, setMax] = useState(String(policy.max_diamonds))
  const [from, setFrom] = useState(String(policy.day_from))
  const [to, setTo] = useState(String(policy.day_to))
  const [msg, setMsg] = useState(policy.closed_message)
  const [saving, setSaving] = useState(false)
  const [err, setErr] = useState('')

  const save = async () => {
    const body = {
      min_diamonds: Number(min) || 0,
      max_diamonds: Number(max) || 0,
      day_from: Number(from) || 0,
      day_to: Number(to) || 0,
      closed_message: msg.trim(),
    }
    if (body.min_diamonds < 1) return setErr('Minimum must be at least 1 diamond.')
    if (body.max_diamonds < body.min_diamonds) return setErr('Maximum must be at least the minimum.')
    if (body.day_from < 1 || body.day_from > 31 || body.day_to < 1 || body.day_to > 31) return setErr('Days must be between 1 and 31.')
    setSaving(true)
    setErr('')
    const r = await put<{ policy: Policy; window: Window }>('/v1/admin/withdrawals/settings', body)
    setSaving(false)
    if (!r.ok) {
      setErr(r.message)
      return
    }
    onSaved(r.data)
  }

  const f = Number(from) || 0
  const t = Number(to) || 0
  const preview =
    f >= 1 && t >= 1
      ? f === t
        ? `Users can request a withdrawal only on the ${ordinal(f)} of each month.`
        : f <= t
          ? `Users can request a withdrawal from the ${ordinal(f)} to the ${ordinal(t)} of each month.`
          : `Users can request from the ${ordinal(f)} through month end and until the ${ordinal(t)} of the next month.`
      : ''

  return (
    <Card title="Withdrawal policy">
      {err ? <div className="err-banner">{err}</div> : null}
      <div className="form-grid">
        <Field label="Minimum diamonds" type="number" min={1} value={min} onChange={(e) => setMin(e.target.value)} hint="Per request. A payment method can raise this." />
        <Field label="Maximum diamonds" type="number" min={1} value={max} onChange={(e) => setMax(e.target.value)} hint="Per request. A payment method can lower this." />
        <Field label="Window opens on day" type="number" min={1} max={31} value={from} onChange={(e) => setFrom(e.target.value)} hint="Day of month, 1–31." />
        <Field label="Window closes on day" type="number" min={1} max={31} value={to} onChange={(e) => setTo(e.target.value)} hint="Same day as “opens” = a single day. 1–31 = always open." />
      </div>
      {preview ? (
        <p className="muted" style={{ margin: '10px 0 0', fontSize: 13 }}>
          {preview}
        </p>
      ) : null}
      <div style={{ marginTop: 12 }}>
        <TextArea
          label="Message when closed"
          hint="Shown in the app outside the window. Leave empty for the default that names the next window."
          rows={2}
          maxLength={300}
          value={msg}
          onChange={(e) => setMsg(e.target.value)}
        />
      </div>
      <div className="form-actions">
        <Button loading={saving} onClick={() => void save()}>
          Save policy
        </Button>
      </div>
    </Card>
  )
}

function RequestList({
  status,
  countryId,
  title,
  onDecided,
  onClose,
}: {
  status: Status
  countryId: number
  title: string
  onDecided: () => void
  onClose: () => void
}) {
  const [rows, setRows] = useState<WithdrawRow[]>([])
  const [cursor, setCursor] = useState('')
  const [loading, setLoading] = useState(true)
  const [more, setMore] = useState(false)
  const [error, setError] = useState('')
  const inflight = useRef<AbortController | null>(null)

  const load = useCallback(
    async (before: string, append: boolean) => {
      inflight.current?.abort()
      const ctl = new AbortController()
      inflight.current = ctl
      append ? setMore(true) : setLoading(true)
      const params = new URLSearchParams({ status, country_id: String(countryId), limit: String(PAGE) })
      if (before) params.set('before_id', before)
      const r = await get<{ items: WithdrawRow[]; next_cursor: string }>(`/v1/admin/withdrawals?${params}`, { signal: ctl.signal })
      if (ctl.signal.aborted) return
      append ? setMore(false) : setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setError('')
      const items = r.data.items || []
      setRows((old) => (append ? [...old, ...items] : items))
      setCursor(r.data.next_cursor || '')
    },
    [status, countryId],
  )

  useEffect(() => {
    void load('', false)
    return () => inflight.current?.abort()
  }, [load])

  const replace = (row: WithdrawRow) => {
    setRows((old) => {
      // A decided request leaves the pending tab; elsewhere it updates in place.
      if (status === 'pending' || (status !== 'all' && status !== row.status)) return old.filter((r) => r.id !== row.id)
      return old.map((r) => (r.id === row.id ? row : r))
    })
    onDecided()
  }

  return (
    <Card
      title={title}
      actions={
        <button type="button" className="admin-icon-btn" aria-label="Close" onClick={onClose}>
          ✕
        </button>
      }
    >
      {error ? <div className="err-banner">{error}</div> : null}
      {loading && rows.length === 0 ? (
        <PageLoader label="Loading requests…" />
      ) : rows.length === 0 ? (
        <p className="muted" style={{ margin: 0 }}>
          No {status === 'all' ? '' : status} requests here.
        </p>
      ) : (
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>User</th>
                <th>Method</th>
                <th>Account</th>
                <th>Diamonds</th>
                <th>Requested</th>
                <th>Status</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <RequestRow key={row.id} row={row} onChanged={replace} />
              ))}
            </tbody>
          </table>
        </div>
      )}
      {cursor ? (
        <div style={{ display: 'flex', justifyContent: 'center', marginTop: 10 }}>
          <Button size="sm" variant="ghost" loading={more} onClick={() => void load(cursor, true)}>
            Load more
          </Button>
        </div>
      ) : null}
    </Card>
  )
}

function StatusPill({ status }: { status: WithdrawRow['status'] }) {
  const style: React.CSSProperties =
    status === 'approved'
      ? { background: 'rgba(22,163,74,.12)', color: '#15803d' }
      : status === 'rejected'
        ? { background: 'rgba(239,68,68,.12)', color: '#b91c1c' }
        : { background: 'rgba(245,158,11,.14)', color: '#b45309' }
  return (
    <span className="status-pill" style={style}>
      {status === 'approved' ? 'Approved' : status === 'rejected' ? 'Rejected' : 'Pending'}
    </span>
  )
}

function Avatar({ url, name, size = 28 }: { url?: string; name: string; size?: number }) {
  const { mediaBase } = useAuth()
  const src = url ? mediaUrl(mediaBase, url) : ''
  return src ? (
    <img src={src} alt="" style={{ width: size, height: size, borderRadius: '50%', objectFit: 'cover', flexShrink: 0 }} loading="lazy" />
  ) : (
    <span
      style={{
        width: size,
        height: size,
        borderRadius: '50%',
        background: 'var(--line)',
        display: 'inline-grid',
        placeItems: 'center',
        fontSize: size * 0.4,
        fontWeight: 700,
        color: 'var(--ink-soft)',
        flexShrink: 0,
      }}
    >
      {name.slice(0, 1).toUpperCase()}
    </span>
  )
}

function RequestRow({ row, onChanged }: { row: WithdrawRow; onChanged: (row: WithdrawRow) => void }) {
  const [busy, setBusy] = useState<'approve' | 'reject' | ''>('')
  const [note, setNote] = useState('')
  const [asking, setAsking] = useState(false)
  const [err, setErr] = useState('')
  const name = row.full_name || `@${row.username}`

  const decide = async (approve: boolean) => {
    if (approve && !window.confirm(`Approve 💎 ${row.diamonds.toLocaleString()} to ${name} via ${row.method_name}? Mark this only once the money is sent.`)) return
    setBusy(approve ? 'approve' : 'reject')
    setErr('')
    const r = await post<WithdrawRow>(`/v1/admin/withdrawals/${row.id}/${approve ? 'approve' : 'reject'}`, { note: note.trim() })
    setBusy('')
    if (!r.ok) {
      setErr(r.message)
      return
    }
    setAsking(false)
    onChanged({ ...row, ...r.data })
  }

  const copyAccount = () => {
    void navigator.clipboard?.writeText(row.account_no)
  }

  return (
    <>
      <tr>
        <td>
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
            <Avatar url={row.avatar_url} name={name} />
            <span style={{ minWidth: 0 }}>
              <Link to={`/users/${row.user_id}`} style={{ fontWeight: 700 }}>
                {name}
              </Link>
              <div className="muted" style={{ fontSize: 11 }}>
                @{row.username} · {row.user_id}
                {row.country ? ` · ${flag(row.iso2)} ${row.country}` : ''}
              </div>
            </span>
          </span>
        </td>
        <td>{row.method_name}</td>
        <td>
          <div style={{ fontWeight: 600 }}>{row.account_title}</div>
          <div className="muted" style={{ fontSize: 12, display: 'inline-flex', gap: 6, alignItems: 'center' }}>
            <code style={{ fontSize: 12 }}>{row.account_no}</code>
            <button type="button" className="admin-icon-btn" style={{ width: 22, height: 22, fontSize: 11 }} title="Copy" onClick={copyAccount}>
              ⧉
            </button>
          </div>
        </td>
        <td>
          <strong>💎 {row.diamonds.toLocaleString()}</strong>
        </td>
        <td>
          <div>{fmtWhen(row.created_at_ms)}</div>
          {row.decided_at_ms ? <div className="muted" style={{ fontSize: 11 }}>decided {fmtWhen(row.decided_at_ms)}</div> : null}
        </td>
        <td>
          <StatusPill status={row.status} />
          {row.note ? <div className="muted" style={{ fontSize: 11, maxWidth: 200 }}>{row.note}</div> : null}
        </td>
        <td style={{ whiteSpace: 'nowrap' }}>
          {row.status === 'pending' ? (
            <span style={{ display: 'inline-flex', gap: 6 }}>
              <Button size="sm" loading={busy === 'approve'} disabled={busy === 'reject'} onClick={() => void decide(true)}>
                Approve
              </Button>
              <Button size="sm" variant={asking ? 'secondary' : 'danger'} disabled={busy !== ''} onClick={() => setAsking((v) => !v)}>
                {asking ? 'Cancel' : 'Reject'}
              </Button>
            </span>
          ) : null}
        </td>
      </tr>
      {asking || err ? (
        <tr>
          <td colSpan={7} style={{ background: 'var(--wash)' }}>
            {err ? <div className="err-banner" style={{ marginBottom: asking ? 8 : 0 }}>{err}</div> : null}
            {asking ? (
              <div style={{ display: 'flex', gap: 8, alignItems: 'flex-end', flexWrap: 'wrap' }}>
                <div style={{ flex: 1, minWidth: 240 }}>
                  <Field
                    label="Reason (shown to the user)"
                    value={note}
                    onChange={(e) => setNote(e.target.value)}
                    maxLength={500}
                    placeholder="Account number does not match the name…"
                  />
                </div>
                <Button size="sm" variant="danger" loading={busy === 'reject'} onClick={() => void decide(false)}>
                  Reject & refund 💎 {row.diamonds.toLocaleString()}
                </Button>
              </div>
            ) : null}
          </td>
        </tr>
      ) : null}
    </>
  )
}
