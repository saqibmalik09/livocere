import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { get, patch, post } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { Loader } from '../ui/Loader'

type Hit = {
  id: string
  username: string
  full_name: string
  avatar_url: string
  email: string
  phone: string
  gender: number
  state: number
  banned: boolean
  ban_reason?: string
  follower_count: number
  following_count: number
  coins: number
  diamonds: number
  beans: number
  allow_screenshots: boolean
  video_count: number
  post_count: number
  role_slugs: string[]
  role_names: string[]
  referral_codes: string[]
  referred_by_id?: string
  referred_by_name?: string
  referred_by_username?: string
  code_used?: string
  device_count: number
  max_device_accounts: number
  created_at: string
}

type Device = {
  device_id: string
  platform: number
  model: string
  key_hash_prefix: string
  account_count: number
  banned: boolean
  last_seen: string
}

type DeviceUser = {
  id: string
  username: string
  full_name: string
  avatar_url: string
  state: number
}

type ListResp<T> = { items: T[] }

const genderLabel = (g: number) => (['—', 'Male', 'Female', 'Prefer not'][g] ?? '—')
const platformLabel = (p: number) => (['?', 'Android', 'iOS', 'Web'][p] ?? '?')
const stateLabel = (h: Hit) => {
  if (h.banned || h.state === 2) return 'Banned'
  if (h.state === 3) return 'Deleted'
  return 'Active'
}

export function AccountsPage() {
  const { mediaBase, can } = useAuth()
  const [q, setQ] = useState('')
  const [query, setQuery] = useState('')
  const [hits, setHits] = useState<Hit[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [selected, setSelected] = useState<Hit | null>(null)
  const [busy, setBusy] = useState(false)

  const [addCoins, setAddCoins] = useState(0)
  const [addDiamonds, setAddDiamonds] = useState(0)
  const [addBeans, setAddBeans] = useState(0)
  const [banReason, setBanReason] = useState('')

  const [devices, setDevices] = useState<Device[]>([])
  const [deviceUsers, setDeviceUsers] = useState<DeviceUser[] | null>(null)
  const [deviceTitle, setDeviceTitle] = useState('')

  const search = useCallback(async (term: string) => {
    if (!term.trim()) {
      setHits([])
      return
    }
    setLoading(true)
    setError('')
    const r = await get<ListResp<Hit>>(`/v1/admin/users/search?q=${encodeURIComponent(term.trim())}&limit=30`)
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setHits(r.data.items || [])
  }, [])

  useEffect(() => {
    if (query) void search(query)
  }, [query, search])

  const onSearch = (e: FormEvent) => {
    e.preventDefault()
    setSelected(null)
    setDeviceUsers(null)
    setQuery(q.trim())
  }

  const refreshSelected = async (id: string) => {
    const r = await get<ListResp<Hit>>(`/v1/admin/users/search?q=${encodeURIComponent(id)}&limit=5`)
    if (r.ok) {
      const found = r.data.items?.find((h) => h.id === id)
      if (found) {
        setSelected(found)
        setHits((prev) => {
          const i = prev.findIndex((h) => h.id === id)
          if (i < 0) return prev
          const next = [...prev]
          next[i] = found
          return next
        })
        const d = await get<ListResp<Device>>(`/v1/admin/users/${id}/devices`)
        if (d.ok) setDevices(d.data.items || [])
      }
    }
  }

  const selectHit = async (h: Hit) => {
    setSelected(h)
    setOk('')
    setError('')
    setDeviceUsers(null)
    setAddCoins(0)
    setAddDiamonds(0)
    setAddBeans(0)
    const r = await get<ListResp<Device>>(`/v1/admin/users/${h.id}/devices`)
    if (r.ok) setDevices(r.data.items || [])
    else setDevices([])
  }

  const act = async (fn: () => Promise<{ ok: boolean; message: string }>, success: string) => {
    setBusy(true)
    setError('')
    setOk('')
    const r = await fn()
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(success)
    if (selected) await refreshSelected(selected.id)
    if (query) await search(query)
  }

  const openDeviceUsers = async (d: Device) => {
    setDeviceTitle(`Accounts on device ${d.key_hash_prefix}… (${d.account_count})`)
    const r = await get<ListResp<DeviceUser>>(`/v1/admin/devices/${d.device_id}/users`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setDeviceUsers(r.data.items || [])
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div className="page-head">
        <h1>Accounts</h1>
        <p>Search by username, email, phone, or name. Open a row to adjust wallet, ban, devices, and screenshots.</p>
      </div>

      <Card>
        <form className="filters filters-compact" onSubmit={onSearch}>
          <Field
            label="Search"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="username, email, phone, or name"
            autoFocus
          />
          <Button type="submit" size="sm" loading={loading} style={{ alignSelf: 'flex-end', minWidth: 80 }}>
            Search
          </Button>
        </form>
        {error ? <div className="err-banner">{error}</div> : null}
        {ok ? <div className="ok-banner">{ok}</div> : null}
      </Card>

      <div className="catalog-split">
        <Card title={query ? `Results for “${query}”` : 'Results'}>
          {loading ? (
            <div style={{ display: 'flex', justifyContent: 'center', padding: 24 }}>
              <Loader />
            </div>
          ) : !query ? (
            <p className="muted">Enter a search above.</p>
          ) : hits.length === 0 ? (
            <p className="muted">No accounts matched.</p>
          ) : (
            <div style={{ overflowX: 'auto' }}>
              <table className="table">
                <thead>
                  <tr>
                    <th>User</th>
                    <th>ID</th>
                    <th>Role</th>
                    <th>Referral</th>
                    <th>Status</th>
                    <th>Social</th>
                    <th>Contact</th>
                    <th>Devices</th>
                    <th>Videos</th>
                  </tr>
                </thead>
                <tbody>
                  {hits.map((h) => {
                    const face = mediaUrl(mediaBase, h.avatar_url)
                    return (
                      <tr
                        key={h.id}
                        className={`row-link${selected?.id === h.id ? ' is-selected' : ''}`}
                        onClick={() => void selectHit(h)}
                      >
                        <td>
                          <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                            {face ? (
                              <img className="thumb" src={face} alt="" loading="lazy" style={{ width: 36, height: 36 }} />
                            ) : (
                              <div className="thumb" style={{ width: 36, height: 36, display: 'grid', placeItems: 'center' }}>
                                {(h.full_name || h.username).slice(0, 1).toUpperCase()}
                              </div>
                            )}
                            <div>
                              <strong>{h.full_name || h.username}</strong>
                              <div className="muted">@{h.username}</div>
                            </div>
                          </div>
                        </td>
                        <td>
                          <code style={{ fontSize: 11 }}>{h.id}</code>
                        </td>
                        <td style={{ fontSize: 12 }}>{(h.role_names || []).join(', ') || '—'}</td>
                        <td style={{ fontSize: 12, maxWidth: 140 }}>
                          {h.referred_by_username ? (
                            <>
                              via @{h.referred_by_username}
                              {h.referred_by_name ? ` (${h.referred_by_name})` : ''}
                              {h.code_used ? <div className="muted">code {h.code_used}</div> : null}
                            </>
                          ) : h.referral_codes?.length ? (
                            h.referral_codes.join(', ')
                          ) : (
                            '—'
                          )}
                        </td>
                        <td>
                          <span className={`status-pill ${h.banned || h.state === 2 ? 'off' : 'on'}`}>
                            {stateLabel(h)}
                          </span>
                        </td>
                        <td style={{ fontSize: 12 }}>
                          {h.follower_count} / {h.following_count}
                          <div className="muted">{genderLabel(h.gender)}</div>
                        </td>
                        <td style={{ fontSize: 12, maxWidth: 160 }}>
                          <div>{h.email || '—'}</div>
                          <div className="muted">{h.phone || '—'}</div>
                        </td>
                        <td style={{ fontSize: 12 }}>
                          {h.device_count} dev
                          <div className="muted">{h.max_device_accounts} acct max</div>
                        </td>
                        <td style={{ fontSize: 12 }}>
                          {h.video_count}
                          <div className="muted">{h.post_count} posts</div>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        <Card title={selected ? `@${selected.username}` : 'Actions'}>
          {!selected ? (
            <p className="muted">Select an account from the results.</p>
          ) : (
            <div className="form-grid">
              <div style={{ display: 'flex', gap: 12, alignItems: 'center' }}>
                {mediaUrl(mediaBase, selected.avatar_url) ? (
                  <img className="thumb-lg" src={mediaUrl(mediaBase, selected.avatar_url)} alt="" style={{ width: 64, height: 64 }} />
                ) : null}
                <div>
                  <strong>{selected.full_name || selected.username}</strong>
                  <div className="muted">ID {selected.id}</div>
                  <Link to={`/users/${selected.id}`} style={{ fontSize: 12, fontWeight: 600 }}>
                    Full profile →
                  </Link>
                </div>
              </div>

              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: 8, fontSize: 13 }}>
                <div>
                  <div className="muted">Coins</div>
                  <strong>{selected.coins.toLocaleString()}</strong>
                </div>
                <div>
                  <div className="muted">Diamonds</div>
                  <strong>{selected.diamonds.toLocaleString()}</strong>
                </div>
                <div>
                  <div className="muted">Beans</div>
                  <strong>{selected.beans.toLocaleString()}</strong>
                </div>
              </div>

              {can('finance.adjust_wallet') ? (
                <div style={{ borderTop: '1px solid var(--line)', paddingTop: 12 }}>
                  <div className="field-label-text">Add wallet balance</div>
                  <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: 8 }}>
                    <Field label="Coins" type="number" value={addCoins} onChange={(e) => setAddCoins(Number(e.target.value) || 0)} />
                    <Field
                      label="Diamonds"
                      type="number"
                      value={addDiamonds}
                      onChange={(e) => setAddDiamonds(Number(e.target.value) || 0)}
                    />
                    <Field label="Beans" type="number" value={addBeans} onChange={(e) => setAddBeans(Number(e.target.value) || 0)} />
                  </div>
                  <Button
                    size="sm"
                    loading={busy}
                    style={{ marginTop: 8 }}
                    disabled={!addCoins && !addDiamonds && !addBeans}
                    onClick={() =>
                      void act(
                        () =>
                          post(`/v1/admin/users/${selected.id}/wallet`, {
                            coins: addCoins,
                            diamonds: addDiamonds,
                            beans: addBeans,
                          }),
                        'Balance updated.',
                      )
                    }
                  >
                    Credit wallet
                  </Button>
                </div>
              ) : null}

              <div style={{ borderTop: '1px solid var(--line)', paddingTop: 12 }}>
                <div className="field-label-text">Account status</div>
                <p className="muted" style={{ margin: '0 0 8px', fontSize: 12 }}>
                  {stateLabel(selected)}
                  {selected.ban_reason ? ` — ${selected.ban_reason}` : ''}
                </p>
                {can('mod.ban_user') ? (
                  <div className="form-actions">
                    {selected.banned || selected.state === 2 ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={busy}
                        onClick={() => void act(() => post(`/v1/admin/users/${selected.id}/unban`, {}), 'User unbanned.')}
                      >
                        Unban
                      </Button>
                    ) : (
                      <>
                        <Field
                          label="Ban reason"
                          value={banReason}
                          onChange={(e) => setBanReason(e.target.value)}
                          placeholder="Optional reason"
                        />
                        <Button
                          size="sm"
                          variant="danger"
                          loading={busy}
                          onClick={() =>
                            void act(
                              () => post(`/v1/admin/users/${selected.id}/ban`, { reason: banReason }),
                              'User banned.',
                            )
                          }
                        >
                          Ban user
                        </Button>
                      </>
                    )}
                  </div>
                ) : null}
              </div>

              <div style={{ borderTop: '1px solid var(--line)', paddingTop: 12 }}>
                <div className="field-label-text">Screenshots</div>
                <p className="muted" style={{ margin: '0 0 8px', fontSize: 12 }}>
                  Currently: {selected.allow_screenshots ? 'Allowed' : 'Blocked'}
                </p>
                <div className="form-actions">
                  <Button
                    size="sm"
                    variant={selected.allow_screenshots ? 'secondary' : 'primary'}
                    loading={busy}
                    onClick={() =>
                      void act(
                        () => patch(`/v1/admin/users/${selected.id}/screenshots`, { allow: !selected.allow_screenshots }),
                        selected.allow_screenshots ? 'Screenshots blocked.' : 'Screenshots allowed.',
                      )
                    }
                  >
                    {selected.allow_screenshots ? 'Disallow screenshots' : 'Allow screenshots'}
                  </Button>
                </div>
              </div>

              <div style={{ borderTop: '1px solid var(--line)', paddingTop: 12 }}>
                <div className="field-label-text">Devices ({devices.length})</div>
                {devices.length === 0 ? (
                  <p className="muted" style={{ fontSize: 12 }}>
                    No devices linked.
                  </p>
                ) : (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 6, marginTop: 8 }}>
                    {devices.map((d) => (
                      <div
                        key={d.device_id}
                        style={{
                          border: '1px solid var(--line)',
                          borderRadius: 8,
                          padding: '8px 10px',
                          fontSize: 12,
                        }}
                      >
                        <div style={{ display: 'flex', justifyContent: 'space-between', gap: 8, flexWrap: 'wrap' }}>
                          <div>
                            <strong>
                              {platformLabel(d.platform)} {d.model || ''}
                            </strong>
                            <div className="muted">
                              {d.key_hash_prefix}… · {d.account_count} accounts
                              {d.banned ? ' · BANNED' : ''}
                            </div>
                          </div>
                          <div style={{ display: 'flex', gap: 6 }}>
                            <Button size="sm" variant="ghost" style={{ minWidth: 0 }} onClick={() => void openDeviceUsers(d)}>
                              List
                            </Button>
                            {can('mod.ban_device') ? (
                              d.banned ? (
                                <Button
                                  size="sm"
                                  variant="secondary"
                                  loading={busy}
                                  style={{ minWidth: 0 }}
                                  onClick={() =>
                                    void act(
                                      () => post(`/v1/admin/devices/${d.device_id}/unban`, {}),
                                      'Device unbanned.',
                                    ).then(() => selectHit(selected))
                                  }
                                >
                                  Unban
                                </Button>
                              ) : (
                                <Button
                                  size="sm"
                                  variant="danger"
                                  loading={busy}
                                  style={{ minWidth: 0 }}
                                  onClick={() =>
                                    void act(
                                      () => post(`/v1/admin/devices/${d.device_id}/ban`, { reason: 'Banned from admin' }),
                                      'Device banned.',
                                    ).then(() => selectHit(selected))
                                  }
                                >
                                  Ban
                                </Button>
                              )
                            ) : null}
                          </div>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              {deviceUsers ? (
                <div style={{ borderTop: '1px solid var(--line)', paddingTop: 12 }}>
                  <div className="field-label-text">{deviceTitle}</div>
                  <Button size="sm" variant="ghost" style={{ marginBottom: 8 }} onClick={() => setDeviceUsers(null)}>
                    Close list
                  </Button>
                  <table className="table">
                    <thead>
                      <tr>
                        <th>User</th>
                        <th>State</th>
                      </tr>
                    </thead>
                    <tbody>
                      {deviceUsers.map((u) => (
                        <tr key={u.id} className="row-link" onClick={() => setQuery(u.username)}>
                          <td>
                            @{u.username}
                            <div className="muted">{u.full_name}</div>
                          </td>
                          <td>{u.state === 2 ? 'Banned' : u.state === 3 ? 'Deleted' : 'Active'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : null}

              <div className="muted" style={{ fontSize: 12 }}>
                Videos {selected.video_count} · Posts {selected.post_count} · Followers {selected.follower_count} ·
                Following {selected.following_count}
              </div>
            </div>
          )}
        </Card>
      </div>
    </div>
  )
}
