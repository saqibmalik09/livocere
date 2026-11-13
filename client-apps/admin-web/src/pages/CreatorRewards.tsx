import { useCallback, useEffect, useRef, useState, type CSSProperties } from 'react'
import { Link } from 'react-router-dom'
import { get } from '../lib/api'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

const PAGE = 50

type RewardRow = {
  id: string
  user_id: string
  post_id?: string
  kind: number // 1 gift credit · 2 milestone bonus
  rule_id?: string
  amount: number
  currency: string
  status: number // 1 paid · 2 claimable · 3 claimed · 4 expired
  note?: string
  created_at: string
  claimed_at?: string
  username: string
  full_name: string
}

type GiftRow = {
  id: string
  sender_id: string
  username: string
  gift_title: string
  count: number
  coins: number
  diamonds: number
  created_at: string
}

const STATUS_NAMES: Record<number, string> = { 1: 'Paid', 2: 'Claimable', 3: 'Claimed', 4: 'Expired' }
const KIND_NAMES: Record<number, string> = { 1: 'Gift credit', 2: 'Milestone bonus' }

const selectStyle: CSSProperties = {
  height: 36,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 10px',
  background: 'var(--surface)',
  fontSize: 13,
}

const fmtAt = (s: string | undefined) => (s ? new Date(s).toLocaleString() : '—')

/**
 * Every creator reward (gift credits held for claim, milestone bonuses),
 * newest first, with user / status / kind filters — plus a per-post gift
 * ledger lookup.
 */
export function CreatorRewardsPage() {
  const [rows, setRows] = useState<RewardRow[]>([])
  const [cursor, setCursor] = useState('')
  const [loading, setLoading] = useState(true)
  const [more, setMore] = useState(false)
  const [error, setError] = useState('')
  const [user, setUser] = useState('')
  const [status, setStatus] = useState('0')
  const [kind, setKind] = useState('0')
  const inflight = useRef<AbortController | null>(null)

  const load = useCallback(
    async (before: string, append: boolean) => {
      inflight.current?.abort()
      const ctl = new AbortController()
      inflight.current = ctl
      if (append) setMore(true)
      else setLoading(true)
      const q = new URLSearchParams({ limit: String(PAGE) })
      if (user.trim()) q.set('user_id', user.trim().replace(/^#/, ''))
      if (status !== '0') q.set('status', status)
      if (kind !== '0') q.set('kind', kind)
      if (before) q.set('cursor', before)
      const r = await get<{ items: RewardRow[]; next_cursor?: string }>(`/v1/admin/creator/rewards?${q}`, {
        signal: ctl.signal,
      })
      if (ctl.signal.aborted) return
      if (append) setMore(false)
      else setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setError('')
      const items = r.data.items || []
      setRows((old) => (append ? [...old, ...items] : items))
      setCursor(r.data.next_cursor || '')
    },
    [user, status, kind],
  )

  useEffect(() => {
    void load('', false)
    return () => inflight.current?.abort()
  }, [load])

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Creator rewards</h1>
          <p>
            Every reward a creator earned: gift credits (held when delivery is claim) and milestone bonuses, with
            where each one stands.
          </p>
        </div>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}

      <Card>
        <div className="withdraw-toolbar" style={{ flexWrap: 'wrap', gap: 8 }}>
          <div style={{ display: 'flex', gap: 8, alignItems: 'flex-end', flexWrap: 'wrap' }}>
            <Field label="User id" placeholder="#id" value={user} onChange={(e) => setUser(e.target.value)} />
            <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Status</span>
              <select style={selectStyle} value={status} onChange={(e) => setStatus(e.target.value)}>
                <option value="0">All</option>
                <option value="1">Paid</option>
                <option value="2">Claimable</option>
                <option value="3">Claimed</option>
                <option value="4">Expired</option>
              </select>
            </label>
            <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Kind</span>
              <select style={selectStyle} value={kind} onChange={(e) => setKind(e.target.value)}>
                <option value="0">All</option>
                <option value="1">Gift credits</option>
                <option value="2">Milestone bonuses</option>
              </select>
            </label>
            <Button size="sm" variant="secondary" onClick={() => void load('', false)}>
              Refresh
            </Button>
          </div>
        </div>

        {loading && rows.length === 0 ? (
          <PageLoader label="Loading rewards…" />
        ) : rows.length === 0 ? (
          <p className="muted" style={{ margin: '16px 0 0' }}>
            No rewards match.
          </p>
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>Creator</th>
                  <th>Kind</th>
                  <th className="num">Amount</th>
                  <th>Status</th>
                  <th>Post</th>
                  <th>Note</th>
                  <th>Earned</th>
                  <th>Claimed</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((x) => (
                  <tr key={x.id}>
                    <td>
                      <Link to={`/users/${x.user_id}`}>{x.full_name || `@${x.username}`}</Link>
                      <div className="muted">@{x.username}</div>
                    </td>
                    <td className="nowrap">{KIND_NAMES[x.kind] || x.kind}</td>
                    <td className="num">
                      <strong>{x.amount.toLocaleString()}</strong> {x.currency}
                    </td>
                    <td className="nowrap">{STATUS_NAMES[x.status] || x.status}</td>
                    <td className="nowrap muted">{x.post_id ? `#${x.post_id}` : '—'}</td>
                    <td className="muted">{x.note || '—'}</td>
                    <td className="nowrap muted">{fmtAt(x.created_at)}</td>
                    <td className="nowrap muted">{fmtAt(x.claimed_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {cursor ? (
          <div style={{ display: 'flex', justifyContent: 'center', marginTop: 12 }}>
            <Button size="sm" variant="ghost" loading={more} onClick={() => void load(cursor, true)}>
              Load more
            </Button>
          </div>
        ) : null}
      </Card>

      <PostGiftsCard />
    </div>
  )
}

/** The gift ledger of one post: who gifted it, what, and when. */
function PostGiftsCard() {
  const [postID, setPostID] = useState('')
  const [rows, setRows] = useState<GiftRow[] | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const lookup = async () => {
    const id = postID.trim().replace(/^#/, '')
    if (!id) return
    setBusy(true)
    setError('')
    const r = await get<{ items: GiftRow[] }>(`/v1/admin/creator/gifts?post_id=${encodeURIComponent(id)}&limit=100`)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      setRows(null)
      return
    }
    setRows(r.data.items || [])
  }

  return (
    <Card>
      <h2 style={{ margin: '0 0 8px', fontSize: 15 }}>Gifts on a post</h2>
      <p className="muted" style={{ margin: '0 0 12px', fontSize: 13 }}>
        Look a post up by id to see every gift sent on it, newest first.
      </p>
      {error ? <div className="err-banner">{error}</div> : null}
      <div style={{ display: 'flex', gap: 8, alignItems: 'flex-end', flexWrap: 'wrap' }}>
        <Field label="Post id" placeholder="#id" value={postID} onChange={(e) => setPostID(e.target.value)} />
        <Button size="sm" variant="secondary" loading={busy} onClick={() => void lookup()}>
          Look up
        </Button>
      </div>
      {rows != null ? (
        rows.length === 0 ? (
          <p className="muted" style={{ margin: '16px 0 0' }}>
            No gifts on that post yet.
          </p>
        ) : (
          <div className="table-wrap" style={{ marginTop: 12 }}>
            <table className="data-table">
              <thead>
                <tr>
                  <th>Sender</th>
                  <th>Gift</th>
                  <th className="num">Count</th>
                  <th className="num">Coins</th>
                  <th className="num">Diamonds</th>
                  <th>When</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((x) => (
                  <tr key={x.id}>
                    <td>
                      <Link to={`/users/${x.sender_id}`}>@{x.username}</Link>
                    </td>
                    <td>{x.gift_title}</td>
                    <td className="num">{x.count.toLocaleString()}</td>
                    <td className="num">{x.coins.toLocaleString()}</td>
                    <td className="num">{x.diamonds.toLocaleString()}</td>
                    <td className="nowrap muted">{fmtAt(x.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )
      ) : null}
    </Card>
  )
}
