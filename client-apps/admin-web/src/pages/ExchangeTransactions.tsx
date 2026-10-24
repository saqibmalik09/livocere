import { useCallback, useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { get } from '../lib/api'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { fmtWhen } from './Sellers'

const PAGE = 50

type ExchangeRow = {
  id: string
  user_id: string
  from_currency: string
  to_currency: string
  amount: number
  converted: number
  fee_amount: number
  received: number
  rate_bps: number
  fee_bps: number
  created_at_ms: number
  username: string
  full_name: string
  avatar_url?: string
}

/**
 * Every exchange (user ↔ system conversion), newest first, with date and
 * user filters. Rates and fees are frozen per record, so history stays
 * truthful after settings change. Nothing to manage here — conversions are
 * instant and final.
 */
export function ExchangeTransactionsPage() {
  const [rows, setRows] = useState<ExchangeRow[]>([])
  const [cursor, setCursor] = useState('')
  const [loading, setLoading] = useState(true)
  const [more, setMore] = useState(false)
  const [error, setError] = useState('')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const [user, setUser] = useState('')
  const inflight = useRef<AbortController | null>(null)

  const load = useCallback(
    async (before: string, append: boolean) => {
      inflight.current?.abort()
      const ctl = new AbortController()
      inflight.current = ctl
      if (append) setMore(true)
      else setLoading(true)
      const q = new URLSearchParams({ limit: String(PAGE) })
      if (from) q.set('from', from)
      if (to) q.set('to', to)
      if (user.trim()) q.set('user', user.trim().replace(/^#/, ''))
      if (before) q.set('before', before)
      const r = await get<{ items: ExchangeRow[]; next_cursor: string }>(`/v1/admin/exchanges?${q}`, {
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
    [from, to, user],
  )

  useEffect(() => {
    void load('', false)
    return () => inflight.current?.abort()
  }, [load])

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Exchanges</h1>
          <p>Every currency conversion users made with the system, with the rate and fee each one was priced at.</p>
        </div>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}

      <Card>
        <div className="withdraw-toolbar" style={{ flexWrap: 'wrap', gap: 8 }}>
          <div style={{ display: 'flex', gap: 8, alignItems: 'flex-end', flexWrap: 'wrap' }}>
            <Field label="From" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
            <Field label="To" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
            <Field label="User id" placeholder="#id" value={user} onChange={(e) => setUser(e.target.value)} />
            <Button size="sm" variant="secondary" onClick={() => void load('', false)}>
              Refresh
            </Button>
          </div>
        </div>

        {loading && rows.length === 0 ? (
          <PageLoader label="Loading exchanges…" />
        ) : rows.length === 0 ? (
          <p className="muted" style={{ margin: '16px 0 0' }}>
            No exchanges match.
          </p>
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>User</th>
                  <th>Pair</th>
                  <th className="num">Spent</th>
                  <th className="num">Converted</th>
                  <th className="num">Fee</th>
                  <th className="num">Received</th>
                  <th className="num">Rate</th>
                  <th>When</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((x) => (
                  <tr key={x.id}>
                    <td>
                      <Link to={`/users/${x.user_id}`}>{x.full_name || `@${x.username}`}</Link>
                      <div className="muted">@{x.username}</div>
                    </td>
                    <td className="nowrap">
                      {x.from_currency} → {x.to_currency}
                    </td>
                    <td className="num">
                      <strong>{x.amount.toLocaleString()}</strong> {x.from_currency}
                    </td>
                    <td className="num">{x.converted.toLocaleString()}</td>
                    <td className="num">
                      {x.fee_amount ? `${x.fee_amount.toLocaleString()} (${(x.fee_bps / 100).toFixed(2).replace(/\.?0+$/, '')}%)` : '—'}
                    </td>
                    <td className="num">
                      {x.received.toLocaleString()} {x.to_currency}
                    </td>
                    <td className="num muted">{(x.rate_bps / 10000).toLocaleString()}×</td>
                    <td className="nowrap muted">{fmtWhen(x.created_at_ms)}</td>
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
    </div>
  )
}
