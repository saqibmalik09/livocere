import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { get, post } from '../lib/api'
import { useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field, TextArea } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { fmtWhen, SellerAvatar } from './Sellers'

type PayrollStatus = 'pending' | 'approved' | 'rejected'

type PayrollRow = {
  id: string
  seller_id: string
  user_id: string
  diamonds: number
  channel: string
  extra_method_name: string
  extra_account_no: string
  note: string
  status: PayrollStatus
  decision_note: string
  created_at_ms: number
  decided_at_ms?: number
  username: string
  full_name: string
  avatar_url?: string
  seller_username: string
  seller_name: string
  seller_avatar?: string
  screenshot_url?: string
  payment_screenshot_url?: string
}

type PayrollMessage = {
  id: string
  sender_id: string
  sender: string
  system: boolean
  body: string
  created_at_ms: number
  screenshot_url?: string
}

type PayrollDetail = {
  request: PayrollRow
  messages: PayrollMessage[]
}

type PayrollStats = {
  pending: number
  pending_diamonds: number
  approved: number
  approved_diamonds: number
  rejected: number
}

const TABS: { key: PayrollStatus | ''; label: string }[] = [
  { key: 'pending', label: 'Pending' },
  { key: 'approved', label: 'Approved' },
  { key: 'rejected', label: 'Rejected' },
  { key: '', label: 'All' },
]

function PayrollPill({ status }: { status: PayrollStatus }) {
  const cls = status === 'approved' ? 'on' : status === 'rejected' ? 'off' : 'warn'
  return <span className={`status-pill ${cls}`}>{status.charAt(0).toUpperCase() + status.slice(1)}</span>
}

function channelLabel(ch: string) {
  if (ch === 'binance') return 'Binance'
  if (ch === 'other') return 'Other'
  return 'Bank'
}

/**
 * Diamond withdraws users send to coin sellers (payroll). The console logs
 * every request and the thread; the seller is the one who pays and decides.
 */
export function SellerPayrollPage() {
  const [status, setStatus] = useState<PayrollStatus | ''>('pending')
  const [q, setQ] = useState('')
  const [rows, setRows] = useState<PayrollRow[]>([])
  const [stats, setStats] = useState<PayrollStats | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [openID, setOpenID] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    const query = new URLSearchParams({ limit: '50' })
    if (status) query.set('status', status)
    if (q.trim()) query.set('q', q.trim())
    const r = await get<{ items: PayrollRow[]; stats: PayrollStats }>(`/v1/admin/sellers/payroll?${query}`)
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setRows(r.data.items || [])
    setStats(r.data.stats || null)
  }, [status, q])

  useEffect(() => {
    void load()
  }, [load])

  if (openID) {
    return (
      <PayrollDetailView
        id={openID}
        onBack={() => {
          setOpenID('')
          void load()
        }}
      />
    )
  }

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Seller payroll</h1>
          <p>Users holding diamonds and asking a seller to pay them. Sellers approve or reject in the app; this is the log.</p>
        </div>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}

      <div className="withdraw-stats">
        <span>
          <em>Pending</em> <strong>{(stats?.pending ?? 0).toLocaleString()}</strong>
        </span>
        <span>
          <em>Held diamonds</em> <strong>{(stats?.pending_diamonds ?? 0).toLocaleString()}</strong>
        </span>
        <span>
          <em>Approved</em> <strong>{(stats?.approved ?? 0).toLocaleString()}</strong>
        </span>
        <span>
          <em>Paid diamonds</em> <strong>{(stats?.approved_diamonds ?? 0).toLocaleString()}</strong>
        </span>
        <span>
          <em>Rejected</em> <strong>{(stats?.rejected ?? 0).toLocaleString()}</strong>
        </span>
      </div>

      <Card>
        <div className="withdraw-toolbar">
          <div className="tabs" style={{ marginBottom: 0 }}>
            {TABS.map((t) => (
              <button
                key={t.key || 'all'}
                type="button"
                className={`tab${status === t.key ? ' is-active' : ''}`}
                onClick={() => setStatus(t.key)}
              >
                {t.label}
              </button>
            ))}
          </div>
          <Field label="" placeholder="Search username…" value={q} onChange={(e) => setQ(e.target.value)} />
          <Button size="sm" variant="secondary" onClick={() => void load()}>
            Refresh
          </Button>
        </div>

        {loading && rows.length === 0 ? (
          <PageLoader label="Loading payroll…" />
        ) : rows.length === 0 ? (
          <p className="muted" style={{ margin: '16px 0 0' }}>
            No {status || ''} payroll requests.
          </p>
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>User</th>
                  <th>Seller</th>
                  <th className="num">Diamonds</th>
                  <th>Payout to</th>
                  <th>Opened</th>
                  <th>Status</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                {rows.map((d) => (
                  <tr key={d.id}>
                    <td>
                      <span className="withdraw-user">
                        <SellerAvatar url={d.avatar_url} name={d.full_name || d.username} />
                        <span>
                          <Link to={`/users/${d.user_id}`} className="withdraw-user-name">
                            {d.full_name || `@${d.username}`}
                          </Link>
                          <div className="muted">@{d.username}</div>
                        </span>
                      </span>
                    </td>
                    <td>
                      <Link to={`/users/${d.seller_id}`}>{d.seller_name || `@${d.seller_username}`}</Link>
                      <div className="muted">@{d.seller_username}</div>
                    </td>
                    <td className="num">{d.diamonds.toLocaleString()}</td>
                    <td>
                      {channelLabel(d.channel)} · {d.extra_method_name}
                      <div className="muted">{d.extra_account_no}</div>
                    </td>
                    <td className="nowrap muted">{fmtWhen(d.created_at_ms)}</td>
                    <td>
                      <PayrollPill status={d.status} />
                    </td>
                    <td className="nowrap">
                      <Button size="sm" variant="secondary" onClick={() => setOpenID(d.id)}>
                        Open
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  )
}

function PayrollDetailView({ id, onBack }: { id: string; onBack: () => void }) {
  const [detail, setDetail] = useState<PayrollDetail | null>(null)
  const [error, setError] = useState('')
  const { can } = useAuth()
  const manage = can('sellers.manage')

  const load = useCallback(async () => {
    const r = await get<PayrollDetail>(`/v1/seller-payroll/${id}`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setDetail(r.data)
  }, [id])

  useEffect(() => {
    void load()
  }, [load])

  if (!detail) {
    return (
      <div className="withdraw-page">
        {error ? <div className="err-banner">{error}</div> : <PageLoader label="Loading request…" />}
        <Button size="sm" variant="secondary" onClick={onBack}>
          ← All payroll
        </Button>
      </div>
    )
  }

  const d = detail.request
  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>
            Payroll #{d.id} <PayrollPill status={d.status} />
          </h1>
          <p>
            <Link to={`/users/${d.user_id}`}>{d.full_name || `@${d.username}`}</Link> →{' '}
            <Link to={`/users/${d.seller_id}`}>{d.seller_name || `@${d.seller_username}`}</Link> ·{' '}
            {d.diamonds.toLocaleString()} diamonds · {fmtWhen(d.created_at_ms)}
          </p>
        </div>
        <Button size="sm" variant="secondary" onClick={onBack}>
          ← All payroll
        </Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}

      <Card title="Payout details">
        <p style={{ margin: 0 }}>
          <strong>{channelLabel(d.channel)}</strong> · {d.extra_method_name} · {d.extra_account_no}
        </p>
        {d.note ? <p className="muted">{d.note}</p> : null}
        {d.decision_note ? (
          <p style={{ margin: '8px 0 0' }}>
            Decision: {d.decision_note}
            {d.decided_at_ms ? <span className="muted"> · {fmtWhen(d.decided_at_ms)}</span> : null}
          </p>
        ) : null}
        <div style={{ display: 'flex', gap: 16, marginTop: 10 }}>
          {d.screenshot_url ? (
            <a href={d.screenshot_url} target="_blank" rel="noreferrer">
              User screenshot
            </a>
          ) : null}
          {d.payment_screenshot_url ? (
            <a href={d.payment_screenshot_url} target="_blank" rel="noreferrer">
              Seller payment proof
            </a>
          ) : null}
        </div>
      </Card>

      <Card title="Conversation">
        <div style={{ display: 'flex', flexDirection: 'column', gap: 10, maxHeight: 480, overflowY: 'auto' }}>
          {detail.messages.map((m) => (
            <div
              key={m.id}
              style={{
                padding: '8px 12px',
                borderRadius: 10,
                background: m.system ? 'var(--surface-2, #f4f4f6)' : 'var(--surface)',
                border: '1px solid var(--line)',
              }}
            >
              <div className="muted" style={{ fontSize: 12, marginBottom: 2 }}>
                {m.system
                  ? 'System'
                  : m.sender_id === d.user_id
                    ? `@${m.sender} (user)`
                    : m.sender_id === d.seller_id
                      ? `@${m.sender} (seller)`
                      : `@${m.sender}`}{' '}
                · {fmtWhen(m.created_at_ms)}
              </div>
              {m.body ? <div style={{ fontSize: 14, whiteSpace: 'pre-wrap' }}>{m.body}</div> : null}
              {m.screenshot_url ? (
                <a href={m.screenshot_url} target="_blank" rel="noreferrer" style={{ fontSize: 13 }}>
                  Screenshot
                </a>
              ) : null}
            </div>
          ))}
          {detail.messages.length === 0 ? <p className="muted">No messages yet.</p> : null}
        </div>
        <ReplyBox id={d.id} manage={manage} onSent={() => void load()} />
      </Card>
    </div>
  )
}

function ReplyBox({ id, manage, onSent }: { id: string; manage: boolean; onSent: () => void }) {
  const [body, setBody] = useState('')
  const [asSystem, setAsSystem] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  const send = async () => {
    if (!body.trim()) return
    setBusy(true)
    setErr('')
    const r = await post(`/v1/seller-payroll/${id}/messages`, { body: body.trim(), as_system: asSystem })
    setBusy(false)
    if (!r.ok) {
      setErr(r.message)
      return
    }
    setBody('')
    onSent()
  }

  return (
    <div style={{ marginTop: 12 }}>
      {err ? (
        <div className="err-banner" style={{ marginBottom: 8 }}>
          {err}
        </div>
      ) : null}
      <TextArea label="Reply" rows={3} value={body} onChange={(e) => setBody(e.target.value)} maxLength={1000} />
      <div style={{ display: 'flex', gap: 12, alignItems: 'center', marginTop: 8 }}>
        {manage ? (
          <label style={{ display: 'flex', alignItems: 'center', gap: 6, cursor: 'pointer', fontSize: 13 }}>
            <input type="checkbox" checked={asSystem} onChange={(e) => setAsSystem(e.target.checked)} />
            Send as system
          </label>
        ) : null}
        <Button size="sm" loading={busy} onClick={() => void send()}>
          Send
        </Button>
      </div>
    </div>
  )
}
