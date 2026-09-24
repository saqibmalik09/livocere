import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { get } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { Loader, PageLoader } from '../ui/Loader'

type UserRow = {
  id: string
  username: string
  full_name: string
  avatar_url: string
  coins: number
  diamonds: number
  created_at: string
}

type ListResp = { items: UserRow[]; next_cursor?: string }

export function UsersPage() {
  const { mediaBase } = useAuth()
  const navigate = useNavigate()
  const [q, setQ] = useState('')
  const [query, setQuery] = useState('')
  const [rows, setRows] = useState<UserRow[]>([])
  const [cursor, setCursor] = useState<string | undefined>()
  const [loading, setLoading] = useState(true)
  const [more, setMore] = useState(false)
  const [error, setError] = useState('')
  const abortRef = useRef<AbortController | null>(null)

  const load = useCallback(
    async (reset: boolean, after?: string) => {
      abortRef.current?.abort()
      const ac = new AbortController()
      abortRef.current = ac
      if (reset) setLoading(true)
      else setMore(true)
      setError('')
      const params = new URLSearchParams({ limit: '40' })
      if (query) params.set('q', query)
      if (after) {
        const [at, id] = after.split('|')
        if (at) params.set('after_at', at)
        if (id) params.set('after_id', id)
      }
      const r = await get<ListResp>(`/v1/admin/users?${params}`, { signal: ac.signal })
      if (ac.signal.aborted) return
      setLoading(false)
      setMore(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      const items = r.data.items || []
      setRows((prev) => (reset ? items : [...prev, ...items]))
      setCursor(r.data.next_cursor || undefined)
    },
    [query],
  )

  useEffect(() => {
    void load(true)
    return () => abortRef.current?.abort()
  }, [load])

  const onSearch = (e: FormEvent) => {
    e.preventDefault()
    setQuery(q.trim())
  }

  if (loading && rows.length === 0) return <PageLoader label="Loading users…" />

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <div className="page-head">
        <h1>Users</h1>
        <p>Newest accounts first. Open a row for profile, wallet, roles, and referral codes.</p>
      </div>

      <Card>
        <form className="filters" onSubmit={onSearch}>
          <Field
            label="Search username"
            placeholder="prefix, e.g. saq"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
          <Button type="submit" style={{ alignSelf: 'flex-end' }}>
            Search
          </Button>
          {query ? (
            <Button
              type="button"
              variant="ghost"
              style={{ alignSelf: 'flex-end' }}
              onClick={() => {
                setQ('')
                setQuery('')
              }}
            >
              Clear
            </Button>
          ) : null}
        </form>

        {error ? <div className="err-banner">{error}</div> : null}

        <div style={{ overflowX: 'auto' }}>
          <table className="table">
            <thead>
              <tr>
                <th>Profile</th>
                <th>Name</th>
                <th>Username</th>
                <th>Coins</th>
                <th>Diamonds</th>
                <th>Joined</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((u) => {
                const face = mediaUrl(mediaBase, u.avatar_url)
                return (
                  <tr key={u.id} className="row-link" onClick={() => navigate(`/users/${u.id}`)}>
                    <td>
                      {face ? (
                        <img className="thumb" src={face} alt="" loading="lazy" />
                      ) : (
                        <div className="thumb" style={{ display: 'grid', placeItems: 'center', fontWeight: 700 }}>
                          {(u.full_name || u.username || '?').slice(0, 1).toUpperCase()}
                        </div>
                      )}
                    </td>
                    <td>{u.full_name || '—'}</td>
                    <td>@{u.username}</td>
                    <td>{u.coins.toLocaleString()}</td>
                    <td>{u.diamonds.toLocaleString()}</td>
                    <td>{new Date(u.created_at).toLocaleDateString()}</td>
                  </tr>
                )
              })}
              {rows.length === 0 ? (
                <tr>
                  <td colSpan={6} className="muted" style={{ padding: 24 }}>
                    No users match.
                  </td>
                </tr>
              ) : null}
            </tbody>
          </table>
        </div>

        {cursor ? (
          <div style={{ marginTop: 14, display: 'flex', justifyContent: 'center' }}>
            <Button variant="secondary" loading={more} onClick={() => void load(false, cursor)}>
              Load more
            </Button>
          </div>
        ) : null}
        {loading ? (
          <div style={{ display: 'flex', justifyContent: 'center', padding: 12 }}>
            <Loader />
          </div>
        ) : null}
      </Card>

      <p className="muted" style={{ margin: 0 }}>
        Tip: click any row for the full profile. <Link to="/">Back to overview</Link>
      </p>
    </div>
  )
}
