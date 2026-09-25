import { useCallback, useEffect, useState } from 'react'
import { get } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

type FrameLogRow = {
  id: string
  user_id: string
  item_id: string
  kind: string
  source: string
  price_paid: number
  days: number
  active: boolean
  expired: boolean
  created_at: string
  expires_at?: string
  item_title: string
  preview_key: string
  username?: string
  full_name?: string
}

type ListResp = { items: FrameLogRow[]; next_cursor?: string }

const dayLabel = (d: number) =>
  d === 0 ? 'Permanent' : d === 1 ? '1 day' : d === 7 ? '1 week' : d === 30 ? '1 month' : d === 90 ? '3 months' : `${d} days`

const kindLabel = (k: string) =>
  k === 'frame' ? 'Frame' : k === 'vip' ? 'VIP' : k === 'entrance' ? 'Entrance' : k === 'bubble' ? 'Bubble' : k === 'badge' ? 'Badge' : k || 'Frame'

/**
 * The store ledger: every purchase and admin grant of any item kind — frame,
 * badge, entrance — newest first: who, which item, which package, what they
 * paid, and whether it is still worn, parked, or expired.
 */
export function FramePurchasesPage() {
  const { mediaBase } = useAuth()
  const [rows, setRows] = useState<FrameLogRow[]>([])
  const [next, setNext] = useState('')
  const [q, setQ] = useState('')
  const [term, setTerm] = useState('')
  const [loading, setLoading] = useState(true)
  const [more, setMore] = useState(false)
  const [error, setError] = useState('')

  const load = useCallback(
    async (before: string, append: boolean) => {
      append ? setMore(true) : setLoading(true)
      const params = new URLSearchParams({ limit: '50' })
      if (term) params.set('q', term)
      if (before) params.set('before_id', before)
      const r = await get<ListResp>(`/v1/admin/frame-purchases?${params}`)
      append ? setMore(false) : setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setError('')
      setRows((old) => (append ? [...old, ...(r.data.items || [])] : r.data.items || []))
      setNext(r.data.next_cursor || '')
    },
    [term],
  )

  useEffect(() => {
    void load('', false)
  }, [load])

  const stateOf = (r: FrameLogRow) => (r.expired ? 'Expired' : r.active ? 'Active' : 'Owned')

  if (loading && rows.length === 0) return <PageLoader label="Loading store purchases…" />

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div className="page-head">
        <h1>Store purchases</h1>
        <p>Every store item bought or assigned — frames, badges, entrance effects — with the coins paid and whether it is still worn.</p>
      </div>

      <Card>
        <form
          className="filters filters-compact"
          onSubmit={(e) => {
            e.preventDefault()
            setTerm(q.trim())
          }}
        >
          <Field
            label="Search user"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Username or name prefix…"
          />
          <Button type="submit" size="sm">
            Search
          </Button>
          {term ? (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={() => {
                setQ('')
                setTerm('')
              }}
            >
              Clear
            </Button>
          ) : null}
        </form>

        {error ? <div className="err-banner">{error}</div> : null}

        {rows.length === 0 ? (
          <p className="muted" style={{ margin: 0 }}>
            No store purchases yet.
          </p>
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>User</th>
                  <th>Item</th>
                  <th>Type</th>
                  <th>Duration</th>
                  <th>Paid</th>
                  <th>Source</th>
                  <th>State</th>
                  <th>Bought</th>
                  <th>Expires</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.id}>
                    <td>
                      <strong>@{r.username || r.user_id}</strong>
                      {r.full_name ? <span className="muted"> {r.full_name}</span> : null}
                    </td>
                    <td>
                      <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                        {r.preview_key ? (
                          <img
                            src={mediaUrl(mediaBase, r.preview_key)}
                            alt=""
                            style={{ width: 28, height: 28, borderRadius: '50%', objectFit: 'cover' }}
                            loading="lazy"
                          />
                        ) : null}
                        {r.item_title}
                      </span>
                    </td>
                    <td>{kindLabel(r.kind)}</td>
                    <td>{dayLabel(r.days)}</td>
                    <td>{r.price_paid > 0 ? `${r.price_paid.toLocaleString()} coins` : 'Free'}</td>
                    <td>{r.source === 'admin' ? 'Admin grant' : 'Purchase'}</td>
                    <td>
                      <span className={`status-pill ${r.expired ? 'off' : 'on'}`}>{stateOf(r)}</span>
                    </td>
                    <td className="muted">{new Date(r.created_at).toLocaleString()}</td>
                    <td className="muted">{r.expires_at ? new Date(r.expires_at).toLocaleString() : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {next ? (
          <div style={{ display: 'flex', justifyContent: 'center', marginTop: 12 }}>
            <Button size="sm" variant="ghost" loading={more} onClick={() => void load(next, true)}>
              Load more
            </Button>
          </div>
        ) : null}
      </Card>
    </div>
  )
}
