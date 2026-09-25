import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { get } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { LevelAsset, type LevelKind } from './Levels'

export type LevelView = {
  level: number
  slug: string
  title?: string
  asset_url?: string
  asset_mime?: string
  threshold_coins: number
  next_coins?: number
}

export type LevelPerson = {
  id: string
  username: string
  full_name: string
  avatar_url?: string
  sent_coins: number
  sent_count: number
  received_coins: number
  received_count: number
  sender_level?: LevelView
  receiver_level?: LevelView
  sender_next: number
  receiver_next: number
}

type ListResp<T> = { items: T[]; next_cursor?: string }

/** Name + level picture as the app shows it next to a person. */
export function LevelBadge({ level, size = 22 }: { level?: LevelView; size?: number }) {
  if (!level) return <span className="muted">—</span>
  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
      <LevelAsset url={level.asset_url || ''} mime={level.asset_mime || ''} size={size} label={`Lv ${level.slug}`} />
      <span style={{ fontSize: 12 }}>
        Lv {level.slug}
        {level.title ? <span className="muted"> · {level.title}</span> : null}
      </span>
    </span>
  )
}

/**
 * Who stands where on each ladder: everyone who has gifted (or been gifted),
 * highest lifetime total first, with their current level. A row opens the
 * person's gifting history.
 */
export function LevelUsersPage() {
  const { mediaBase } = useAuth()
  const navigate = useNavigate()
  const [kind, setKind] = useState<LevelKind>('sender')
  const [rows, setRows] = useState<LevelPerson[]>([])
  const [next, setNext] = useState('')
  const [q, setQ] = useState('')
  const [term, setTerm] = useState('')
  const [loading, setLoading] = useState(true)
  const [more, setMore] = useState(false)
  const [error, setError] = useState('')

  const load = useCallback(
    async (cursor: string, append: boolean) => {
      append ? setMore(true) : setLoading(true)
      const params = new URLSearchParams({ kind, limit: '50' })
      if (term) params.set('q', term)
      if (cursor) {
        const [coins, user] = cursor.split('|')
        if (coins && user) {
          params.set('cursor_coins', coins)
          params.set('cursor_user', user)
        }
      }
      const r = await get<ListResp<LevelPerson>>(`/v1/admin/levels/users?${params}`)
      append ? setMore(false) : setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setError('')
      setRows((old) => (append ? [...old, ...(r.data.items || [])] : r.data.items || []))
      setNext(r.data.next_cursor || '')
    },
    [kind, term],
  )

  useEffect(() => {
    void load('', false)
  }, [load])

  const sender = kind === 'sender'

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div className="page-head">
        <h1>Level users</h1>
        <p>Everyone on the {sender ? 'sender' : 'receiver'} ladder, highest total first. Open a person for their full gifting history.</p>
      </div>
      <div className="tabs">
        <button type="button" className={`tab${sender ? ' is-active' : ''}`} onClick={() => setKind('sender')}>
          Senders
        </button>
        <button type="button" className={`tab${!sender ? ' is-active' : ''}`} onClick={() => setKind('receiver')}>
          Receivers
        </button>
      </div>

      <Card>
        <form
          className="filters filters-compact"
          onSubmit={(e) => {
            e.preventDefault()
            setTerm(q.trim())
          }}
        >
          <Field label="Search user" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Username or name prefix…" />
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

        {loading && rows.length === 0 ? (
          <PageLoader label="Loading…" />
        ) : rows.length === 0 ? (
          <p className="muted" style={{ margin: 0 }}>
            Nobody has {sender ? 'sent' : 'received'} a gift yet.
          </p>
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>#</th>
                  <th>User</th>
                  <th>{sender ? 'Coins sent' : 'Coins received'}</th>
                  <th>Gifts</th>
                  <th>Current level</th>
                  <th>Next level at</th>
                  <th>{sender ? 'Received' : 'Sent'}</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((p, i) => {
                  const level = sender ? p.sender_level : p.receiver_level
                  const coins = sender ? p.sent_coins : p.received_coins
                  const count = sender ? p.sent_count : p.received_count
                  const nextAt = sender ? p.sender_next : p.receiver_next
                  return (
                    <tr key={p.id} style={{ cursor: 'pointer' }} onClick={() => navigate(`/level-users/${p.id}`)}>
                      <td className="muted">{i + 1}</td>
                      <td>
                        <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                          {p.avatar_url ? (
                            <img
                              src={mediaUrl(mediaBase, p.avatar_url)}
                              alt=""
                              style={{ width: 28, height: 28, borderRadius: '50%', objectFit: 'cover' }}
                              loading="lazy"
                            />
                          ) : (
                            <span style={{ width: 28, height: 28, borderRadius: '50%', background: 'var(--line)' }} />
                          )}
                          <span>
                            <strong>{p.full_name || `@${p.username}`}</strong>
                            <div className="muted" style={{ fontSize: 11 }}>
                              @{p.username} · {p.id}
                            </div>
                          </span>
                        </span>
                      </td>
                      <td>
                        <strong>{coins.toLocaleString()}</strong>
                      </td>
                      <td>{count.toLocaleString()}</td>
                      <td>
                        <LevelBadge level={level} />
                      </td>
                      <td className="muted">{nextAt > 0 ? `${nextAt.toLocaleString()} coins` : level ? 'Top level' : 'No ladder'}</td>
                      <td className="muted">{(sender ? p.received_coins : p.sent_coins).toLocaleString()}</td>
                    </tr>
                  )
                })}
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
