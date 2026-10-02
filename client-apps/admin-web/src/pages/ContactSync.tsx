import { useCallback, useEffect, useRef, useState } from 'react'

import { get } from '../lib/api'

import { Button } from '../ui/Button'

import { Card } from '../ui/Field'

import { PageLoader } from '../ui/Loader'

type Contact = {
  number: string
  matched_user_id?: string
  matched_username?: string
  matched_full_name?: string
}

type Row = {
  id: string
  username: string
  full_name: string
  avatar_url: string
  enabled: boolean
  gallery_allowed: boolean
  contacts_count: number
  matched_count: number
  contacts: Contact[]
  last_synced_at?: string
  created_at: string
}

type Page = {
  items: Row[]
  next_cursor?: string
}

const when = (iso?: string) => (iso ? new Date(iso).toLocaleString() : '—')

/**
 * Find-friends status for every account that reported any contact or gallery
 * state: did they opt in, how many numbers did they sync, how many matched,
 * and is their gallery permission granted.
 *
 * Raw contact numbers are displayed exactly as stored.
 */
export function ContactSyncPage() {
  const [rows, setRows] = useState<Row[]>([])
  const [cursor, setCursor] = useState<string | undefined>(undefined)
  const [query, setQuery] = useState('')
  const [loading, setLoading] = useState(true)
  const [more, setMore] = useState(false)
  const [error, setError] = useState('')
  const reqId = useRef(0)

  const load = useCallback(async (q: string, after?: string) => {
    const mine = ++reqId.current

    if (after) {
      setMore(true)
    } else {
      setLoading(true)
    }

    const params = new URLSearchParams()

    if (q.trim()) {
      params.set('q', q.trim())
    }

    if (after) {
      params.set('after_id', after)
    }

    params.set('limit', '40')

    const r = await get<Page>(
      `/v1/admin/contact-sync?${params.toString()}`,
    )

    if (mine !== reqId.current) {
      return
    }

    setLoading(false)
    setMore(false)

    if (!r.ok) {
      setError(r.message)
      return
    }

    setError('')

    setRows((prev) =>
      after ? [...prev, ...r.data.items] : r.data.items,
    )

    setCursor(r.data.next_cursor)
  }, [])

  // Debounced search; first load runs immediately.
  useEffect(() => {
    const t = setTimeout(
      () => void load(query),
      query ? 300 : 0,
    )

    return () => clearTimeout(t)
  }, [query, load])

  if (loading && rows.length === 0) {
    return error ? (
      <div className="err-banner">{error}</div>
    ) : (
      <PageLoader label="Loading contact sync…" />
    )
  }

  return (
    <div className="rates-page">
      <div className="page-head">
        <h1>Contact sync</h1>

        <p>
          Who turned on find friends, how many contacts they synced and
          how many matched, including the raw contact numbers and matched
          account details. Numbers are stored and displayed exactly as
          received.
        </p>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}

      <Card>
        <div
          style={{
            display: 'flex',
            gap: 8,
            marginBottom: 12,
            maxWidth: 420,
          }}
        >
          <input
            className="accounts-search-input"
            placeholder="Search by username"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>

        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>User</th>
                <th>Find friends</th>
                <th>Contacts</th>
                <th>Matched</th>
                <th>Contact numbers</th>
                <th>Gallery</th>
                <th>Last synced</th>
              </tr>
            </thead>

            <tbody>
              {rows.map((row) => (
                <tr key={row.id}>
                  <td>
                    <strong>
                      {row.full_name || `@${row.username}`}
                    </strong>

                    <div
                      className="muted"
                      style={{ fontSize: 12 }}
                    >
                      @{row.username} · {row.id}
                    </div>
                  </td>

                  <td>
                    <span
                      className={`status-pill ${
                        row.enabled ? 'on' : 'off'
                      }`}
                    >
                      {row.enabled ? 'On' : 'Off'}
                    </span>
                  </td>

                  <td>
                    {row.contacts_count.toLocaleString()}
                  </td>

                  <td>
                    {row.matched_count.toLocaleString()}
                  </td>

                  <td>
                    {row.contacts?.length ? (
                      <div
                        style={{
                          display: 'flex',
                          flexDirection: 'column',
                          gap: 8,
                          minWidth: 260,
                        }}
                      >
                        {row.contacts.map((contact, index) => (
                          <div
                            key={`${contact.number}-${index}`}
                            style={{
                              padding: '6px 8px',
                              borderRadius: 6,
                              background: 'rgba(255,255,255,0.03)',
                            }}
                          >
                            <strong
                              style={{
                                display: 'block',
                                wordBreak: 'break-all',
                              }}
                            >
                              {contact.number}
                            </strong>

                            {contact.matched_username ? (
                              <div
                                className="muted"
                                style={{
                                  fontSize: 12,
                                  marginTop: 2,
                                }}
                              >
                                {contact.matched_full_name ||
                                  `@${contact.matched_username}`}
                                {' · '}
                                @{contact.matched_username}

                                {contact.matched_user_id ? (
                                  <>
                                    {' · '}
                                    {contact.matched_user_id}
                                  </>
                                ) : null}
                              </div>
                            ) : (
                              <div
                                className="muted"
                                style={{
                                  fontSize: 12,
                                  marginTop: 2,
                                }}
                              >
                                Not matched
                              </div>
                            )}
                          </div>
                        ))}
                      </div>
                    ) : (
                      <span className="muted">—</span>
                    )}
                  </td>

                  <td>
                    <span
                      className={`status-pill ${
                        row.gallery_allowed ? 'on' : 'off'
                      }`}
                    >
                      {row.gallery_allowed ? 'Allowed' : 'No'}
                    </span>
                  </td>

                  <td
                    className="muted"
                    style={{ fontSize: 12 }}
                  >
                    {when(row.last_synced_at)}
                  </td>
                </tr>
              ))}

              {rows.length === 0 ? (
                <tr>
                  <td
                    colSpan={7}
                    className="muted"
                    style={{
                      textAlign: 'center',
                      padding: 24,
                    }}
                  >
                    No accounts have reported contact or gallery
                    status yet.
                  </td>
                </tr>
              ) : null}
            </tbody>
          </table>
        </div>

        {cursor ? (
          <div style={{ marginTop: 12 }}>
            <Button
              size="sm"
              variant="secondary"
              loading={more}
              onClick={() => void load(query, cursor)}
            >
              Load more
            </Button>
          </div>
        ) : null}
      </Card>
    </div>
  )
}