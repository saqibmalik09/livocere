import { useCallback, useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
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

type FrameCat = { id: string; title: string; status: number }

type FrameItemRow = {
  item: { id: string; category_id: string; kind: string; title: string; preview_key: string; status: number }
  prices: Array<{ days: number; coin_price: number }>
}

const frameDayLabel = (d: number) =>
  d === 0 ? 'Permanent' : d === 1 ? '1 day' : d === 7 ? '1 week' : d === 30 ? '1 month' : d === 90 ? '3 months' : `${d} days`

const itemKindLabel = (k: string) =>
  k === 'frame' ? 'Frame' : k === 'vip' ? 'VIP' : k === 'entrance' ? 'Entrance' : k === 'bubble' ? 'Bubble' : k === 'badge' ? 'Badge' : k || 'Frame'

function parseWhole(raw: string): number | null {
  const t = raw.trim()
  if (!/^\d+$/.test(t)) return null
  const n = Number(t)
  if (!Number.isSafeInteger(n) || n < 0) return null
  return n
}

function changeHint(next: number, current: number, unit: string) {
  const d = next - current
  if (d === 0) return `No change — stays at ${current.toLocaleString()} ${unit}`
  if (d > 0) return `Will add ${d.toLocaleString()} ${unit} → ${next.toLocaleString()}`
  return `Will remove ${Math.abs(d).toLocaleString()} ${unit} → ${next.toLocaleString()}`
}

/**
 * Grant a store item (frame, badge, entrance…) from the dashboard:
 * category → item → duration → assign. The grant is free (source=admin), the
 * user wears it at once, and it shows up both in their own listing and on the
 * Store purchases log.
 */
function AssignFrameCard({ userId }: { userId: string }) {
  const { mediaBase } = useAuth()
  const [cats, setCats] = useState<FrameCat[]>([])
  const [rows, setRows] = useState<FrameItemRow[]>([])
  const [catId, setCatId] = useState('')
  const [itemId, setItemId] = useState('')
  const [days, setDays] = useState<string>('')
  const [customDays, setCustomDays] = useState('7')
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState('')
  const [err, setErr] = useState('')

  useEffect(() => {
    void (async () => {
      const [c, i] = await Promise.all([
        get<ListResp<FrameCat>>('/v1/admin/store-categories?status=1'),
        get<ListResp<FrameItemRow>>('/v1/admin/store-items?status=1'),
      ])
      if (c.ok) setCats(c.data.items || [])
      if (i.ok) setRows(i.data.items || [])
    })()
  }, [])

  const inCat = rows.filter((r) => !catId || r.item.category_id === catId)
  const picked = rows.find((r) => r.item.id === itemId)
  const previewUrl = picked?.item.preview_key ? mediaUrl(mediaBase, picked.item.preview_key) : ''
  const effectiveDays = days === 'custom' ? Math.max(0, Number(customDays) || 0) : Number(days)

  const assign = async () => {
    if (!picked || days === '') return
    setBusy(true)
    setErr('')
    setMsg('')
    const r = await post(`/v1/admin/users/${userId}/frame`, { item_id: picked.item.id, days: effectiveDays })
    setBusy(false)
    if (!r.ok) {
      setErr(r.message)
      return
    }
    setMsg(`Assigned “${picked.item.title}” for ${frameDayLabel(effectiveDays)}.`)
  }

  return (
    <Card title="Assign store item">
      {err ? <div className="err-banner">{err}</div> : null}
      {msg ? <div className="ok-banner">{msg}</div> : null}
      <div className="accounts-stack-fields">
        <label className="field-label">
          Category
          <select
            className="accounts-select"
            value={catId}
            onChange={(e) => {
              setCatId(e.target.value)
              setItemId('')
            }}
          >
            <option value="">All categories</option>
            {cats.map((c) => (
              <option key={c.id} value={c.id}>
                {c.title}
              </option>
            ))}
          </select>
        </label>
        <label className="field-label">
          Item
          <select
            className="accounts-select"
            value={itemId}
            onChange={(e) => {
              setItemId(e.target.value)
              setDays('')
            }}
          >
            <option value="">Choose an item…</option>
            {inCat.map((r) => (
              <option key={r.item.id} value={r.item.id}>
                {itemKindLabel(r.item.kind)} — {r.item.title}
              </option>
            ))}
          </select>
        </label>
        <label className="field-label">
          Duration
          <select
            className="accounts-select"
            value={days}
            onChange={(e) => setDays(e.target.value)}
            disabled={!picked}
          >
            <option value="">Choose duration…</option>
            {(picked?.prices || []).map((p) => (
              <option key={p.days} value={String(p.days)}>
                {frameDayLabel(p.days)}
              </option>
            ))}
            <option value="custom">Custom days…</option>
          </select>
        </label>
        {days === 'custom' ? (
          <Field
            label="Days (0 = permanent)"
            type="number"
            min={0}
            value={customDays}
            onChange={(e) => setCustomDays(e.target.value)}
          />
        ) : null}
      </div>
      <div style={{ display: 'flex', alignItems: 'center', gap: 12, marginTop: 10, flexWrap: 'wrap' }}>
        {previewUrl ? (
          <img src={previewUrl} alt="" style={{ width: 44, height: 44, borderRadius: '50%', objectFit: 'cover' }} />
        ) : null}
        <Button size="sm" loading={busy} disabled={!picked || days === ''} onClick={() => void assign()}>
          Assign frame
        </Button>
      </div>
      <p className="muted" style={{ fontSize: 12, marginBottom: 0 }}>
        Free grant — no coins move. The user wears it at once and it is logged under Store purchases.
      </p>
    </Card>
  )
}

const genderLabel = (g: number) => (['—', 'Male', 'Female', 'Prefer not'][g] ?? '—')
const platformLabel = (p: number) => (['?', 'Android', 'iOS', 'Web'][p] ?? '?')
const stateLabel = (h: Hit) => {
  if (h.banned || h.state === 2) return 'Banned'
  if (h.state === 3) return 'Deleted'
  return 'Active'
}

export function AccountsPage() {
  const { mediaBase, can } = useAuth()
  const [params, setParams] = useSearchParams()
  const [q, setQ] = useState('')
  const [suggestions, setSuggestions] = useState<Hit[]>([])
  const [suggestOpen, setSuggestOpen] = useState(false)
  const [suggestLoading, setSuggestLoading] = useState(false)
  const [highlight, setHighlight] = useState(0)

  const [user, setUser] = useState<Hit | null>(null)
  const [devices, setDevices] = useState<Device[]>([])
  const [deviceUsers, setDeviceUsers] = useState<DeviceUser[] | null>(null)
  const [deviceTitle, setDeviceTitle] = useState('')

  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [busy, setBusy] = useState(false)
  const [loadingUser, setLoadingUser] = useState(false)

  const [editCoins, setEditCoins] = useState('')
  const [editBeans, setEditBeans] = useState('')
  const [diamondOpen, setDiamondOpen] = useState(false)
  const [editDiamonds, setEditDiamonds] = useState('')
  const [banReason, setBanReason] = useState('')

  const wrapRef = useRef<HTMLDivElement>(null)
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const abortRef = useRef<AbortController | null>(null)

  const fetchSuggestions = useCallback(async (term: string) => {
    abortRef.current?.abort()
    const t = term.trim()
    if (t.length < 1) {
      setSuggestions([])
      setSuggestOpen(false)
      setSuggestLoading(false)
      return
    }
    const ac = new AbortController()
    abortRef.current = ac
    setSuggestLoading(true)
    const r = await get<ListResp<Hit>>(`/v1/admin/users/search?q=${encodeURIComponent(t)}&limit=8`, {
      signal: ac.signal,
    })
    if (ac.signal.aborted) return
    setSuggestLoading(false)
    if (!r.ok) {
      setSuggestions([])
      return
    }
    setSuggestions(r.data.items || [])
    setSuggestOpen(true)
    setHighlight(0)
  }, [])

  useEffect(() => {
    if (debounceRef.current) clearTimeout(debounceRef.current)
    debounceRef.current = setTimeout(() => void fetchSuggestions(q), 220)
    return () => {
      if (debounceRef.current) clearTimeout(debounceRef.current)
    }
  }, [q, fetchSuggestions])

  useEffect(() => {
    const onDoc = (e: MouseEvent) => {
      if (!wrapRef.current?.contains(e.target as Node)) setSuggestOpen(false)
    }
    document.addEventListener('mousedown', onDoc)
    return () => document.removeEventListener('mousedown', onDoc)
  }, [])

  useEffect(() => {
    if (!diamondOpen) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setDiamondOpen(false)
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [diamondOpen])

  const loadUser = async (h: Hit) => {
    setSuggestOpen(false)
    setQ(`@${h.username}`)
    setSuggestions([])
    setUser(h)
    setOk('')
    setError('')
    setDeviceUsers(null)
    setEditCoins(String(h.coins))
    setEditBeans(String(h.beans))
    setDiamondOpen(false)
    setBanReason('')
    setLoadingUser(true)
    // Re-fetch by id for freshest data
    const r = await get<ListResp<Hit>>(`/v1/admin/users/search?q=${encodeURIComponent(h.id)}&limit=3`)
    const fresh = r.ok ? r.data.items?.find((x) => x.id === h.id) || h : h
    setUser(fresh)
    setEditCoins(String(fresh.coins))
    setEditBeans(String(fresh.beans))
    const d = await get<ListResp<Device>>(`/v1/admin/users/${fresh.id}/devices`)
    setDevices(d.ok ? d.data.items || [] : [])
    setLoadingUser(false)
  }

  useEffect(() => {
    const id = params.get('id')
    if (!id) return
    let cancelled = false
    void (async () => {
      const r = await get<ListResp<Hit>>(`/v1/admin/users/search?q=${encodeURIComponent(id)}&limit=3`)
      if (cancelled) return
      const hit = r.ok ? r.data.items?.find((x) => x.id === id) : undefined
      if (hit) void loadUser(hit)
      const next = new URLSearchParams(params)
      next.delete('id')
      setParams(next, { replace: true })
    })()
    return () => {
      cancelled = true
    }
    // Open once from Overview search (?id=).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const reloadUser = async () => {
    if (!user) return
    const r = await get<ListResp<Hit>>(`/v1/admin/users/search?q=${encodeURIComponent(user.id)}&limit=3`)
    if (r.ok) {
      const fresh = r.data.items?.find((x) => x.id === user.id)
      if (fresh) {
        setUser(fresh)
        setEditCoins(String(fresh.coins))
        setEditBeans(String(fresh.beans))
        if (diamondOpen) setEditDiamonds(String(fresh.diamonds))
      }
    }
    const d = await get<ListResp<Device>>(`/v1/admin/users/${user.id}/devices`)
    if (d.ok) setDevices(d.data.items || [])
  }

  const act = async (fn: () => Promise<{ ok: boolean; message: string }>, success: string) => {
    setBusy(true)
    setError('')
    setOk('')
    const r = await fn()
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return false
    }
    setOk(success)
    await reloadUser()
    return true
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (!suggestOpen || suggestions.length === 0) {
      if (e.key === 'Enter' && suggestions.length === 1) {
        e.preventDefault()
        void loadUser(suggestions[0])
      }
      return
    }
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      setHighlight((i) => Math.min(i + 1, suggestions.length - 1))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      setHighlight((i) => Math.max(i - 1, 0))
    } else if (e.key === 'Enter') {
      e.preventDefault()
      const pick = suggestions[highlight]
      if (pick) void loadUser(pick)
    } else if (e.key === 'Escape') {
      setSuggestOpen(false)
    }
  }

  const openDeviceUsers = async (d: Device) => {
    setDeviceTitle(`${platformLabel(d.platform)} ${d.model || ''} · ${d.account_count} accounts`)
    const r = await get<ListResp<DeviceUser>>(`/v1/admin/devices/${d.device_id}/users`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setDeviceUsers(r.data.items || [])
  }

  const face = user ? mediaUrl(mediaBase, user.avatar_url) : ''
  const nextCoins = parseWhole(editCoins)
  const nextBeans = parseWhole(editBeans)
  const nextDiamonds = parseWhole(editDiamonds)
  const coinsDelta = user && nextCoins !== null ? nextCoins - user.coins : 0
  const beansDelta = user && nextBeans !== null ? nextBeans - user.beans : 0
  const diamondsDelta = user && nextDiamonds !== null ? nextDiamonds - user.diamonds : 0

  return (
    <div className="accounts-page">
      <div className="page-head">
        <h1>Search</h1>
        <p>Find a person by username, email, phone, or name, then pick them from the list.</p>
      </div>

      <Card>
        <div className="accounts-search" ref={wrapRef}>
          <label className="field-label" style={{ width: '100%' }}>
            Search
            <div className="accounts-search-row">
              <input
                className="accounts-search-input"
                value={q}
                onChange={(e) => {
                  setQ(e.target.value)
                  setSuggestOpen(true)
                }}
                onFocus={() => suggestions.length > 0 && setSuggestOpen(true)}
                onKeyDown={onKeyDown}
                placeholder="Start typing username, email, phone, or name…"
                autoComplete="off"
                autoFocus
              />
              {suggestLoading ? (
                <span className="accounts-search-spin">
                  <Loader size={16} />
                </span>
              ) : null}
            </div>
          </label>

          {suggestOpen && (suggestions.length > 0 || (q.trim() && !suggestLoading)) ? (
            <ul className="accounts-suggest" role="listbox">
              {suggestions.length === 0 ? (
                <li className="accounts-suggest-empty">No matches</li>
              ) : (
                suggestions.map((s, i) => {
                  const av = mediaUrl(mediaBase, s.avatar_url)
                  return (
                    <li key={s.id}>
                      <button
                        type="button"
                        className={`accounts-suggest-item${i === highlight ? ' is-active' : ''}`}
                        onMouseEnter={() => setHighlight(i)}
                        onClick={() => void loadUser(s)}
                      >
                        {av ? (
                          <img src={av} alt="" className="accounts-suggest-av" loading="lazy" />
                        ) : (
                          <span className="accounts-suggest-av accounts-suggest-av--letter">
                            {(s.full_name || s.username).slice(0, 1).toUpperCase()}
                          </span>
                        )}
                        <span className="accounts-suggest-text">
                          <strong>@{s.username}</strong>
                          <span className="muted">
                            {s.full_name || '—'}
                            {s.email ? ` · ${s.email}` : ''}
                          </span>
                        </span>
                        <span className={`status-pill ${s.banned || s.state === 2 ? 'off' : 'on'}`}>
                          {stateLabel(s)}
                        </span>
                      </button>
                    </li>
                  )
                })
              )}
            </ul>
          ) : null}
        </div>
        {error ? <div className="err-banner" style={{ marginTop: 12 }}>{error}</div> : null}
        {ok ? <div className="ok-banner" style={{ marginTop: 12 }}>{ok}</div> : null}
      </Card>

      {!user ? (
        <Card>
          <p className="muted" style={{ margin: 0, textAlign: 'center', padding: '28px 12px' }}>
            Type above and pick a result to open wallet, ban, devices, and store grants.
          </p>
        </Card>
      ) : loadingUser && !user.id ? (
        <div style={{ display: 'flex', justifyContent: 'center', padding: 40 }}>
          <Loader />
        </div>
      ) : (
        <div className="accounts-detail">
          {/* Header */}
          <Card>
            <div className="accounts-hero">
              {face ? (
                <img src={face} alt="" className="accounts-hero-av" />
              ) : (
                <div className="accounts-hero-av accounts-hero-av--letter">
                  {(user.full_name || user.username).slice(0, 1).toUpperCase()}
                </div>
              )}
              <div className="accounts-hero-main">
                <div className="accounts-hero-title">
                  <h2>{user.full_name || user.username}</h2>
                  <span className={`status-pill ${user.banned || user.state === 2 ? 'off' : 'on'}`}>
                    {stateLabel(user)}
                  </span>
                </div>
                <div className="muted">
                  @{user.username} · ID <code>{user.id}</code>
                </div>
                <div className="chip-row" style={{ marginTop: 8 }}>
                  {(user.role_names || []).map((n) => (
                    <span key={n} className="chip">
                      {n}
                    </span>
                  ))}
                </div>
              </div>
              <Button size="sm" variant="ghost" onClick={() => setUser(null)}>
                Clear
              </Button>
            </div>

            <div className="accounts-wallet-row">
              <div className="accounts-wallet-stat">
                <span className="muted">Coins</span>
                <strong>{user.coins.toLocaleString()}</strong>
              </div>
              <div className="accounts-wallet-stat">
                <span className="muted">Beans</span>
                <strong>{user.beans.toLocaleString()}</strong>
              </div>
              <div className="accounts-wallet-stat accounts-wallet-stat--wide">
                <span className="muted">Diamonds</span>
                <strong>{user.diamonds.toLocaleString()}</strong>
                {can('finance.adjust_wallet') ? (
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      setEditDiamonds(String(user.diamonds))
                      setDiamondOpen(true)
                    }}
                  >
                    Edit diamonds
                  </Button>
                ) : null}
              </div>
            </div>

            <div className="accounts-stats">
              <Link className="accounts-stat-link" to={`/accounts/${user.id}/followers`}>
                <span className="muted">Followers</span>
                <strong>{user.follower_count}</strong>
              </Link>
              <Link className="accounts-stat-link" to={`/accounts/${user.id}/following`}>
                <span className="muted">Following</span>
                <strong>{user.following_count}</strong>
              </Link>
              <Link className="accounts-stat-link" to={`/accounts/${user.id}/videos`}>
                <span className="muted">Videos</span>
                <strong>{user.video_count}</strong>
              </Link>
              <Link className="accounts-stat-link" to={`/accounts/${user.id}/posts`}>
                <span className="muted">Posts</span>
                <strong>{user.post_count}</strong>
              </Link>
              <div>
                <span className="muted">Devices</span>
                <strong>{user.device_count}</strong>
              </div>
            </div>
          </Card>

          {/* Profile facts */}
          <div className="accounts-grid">
            <Card title="Profile">
              <dl className="accounts-dl">
                <dt>Email</dt>
                <dd>{user.email || '—'}</dd>
                <dt>Phone</dt>
                <dd>{user.phone || '—'}</dd>
                <dt>Gender</dt>
                <dd>{genderLabel(user.gender)}</dd>
                <dt>Joined</dt>
                <dd>{new Date(user.created_at).toLocaleString()}</dd>
                <dt>Screenshots</dt>
                <dd>{user.allow_screenshots ? 'Allowed' : 'Blocked'}</dd>
                <dt>Referral codes</dt>
                <dd>{user.referral_codes?.length ? user.referral_codes.join(', ') : '—'}</dd>
                <dt>Referred by</dt>
                <dd>
                  {user.referred_by_username ? (
                    <>
                      @{user.referred_by_username}
                      {user.referred_by_name ? ` (${user.referred_by_name})` : ''}
                      {user.code_used ? ` · code ${user.code_used}` : ''}
                    </>
                  ) : (
                    '—'
                  )}
                </dd>
              </dl>
              <Link to={`/users/${user.id}`} className="accounts-link">
                Open classic profile page →
              </Link>
            </Card>

            {can('finance.adjust_wallet') ? (
              <div className="accounts-span-2">
              <Card title="Edit balance">
                <p className="muted" style={{ marginTop: 0, fontSize: 12 }}>
                  Fields open with the current totals. Raise a number to add, lower it to remove. Diamonds are edited from the wallet row above.
                </p>
                <div className="accounts-wallet-edit">
                  <Field
                    label={`Coins — now ${user.coins.toLocaleString()}`}
                    type="number"
                    min={0}
                    step={1}
                    value={editCoins}
                    onChange={(e) => setEditCoins(e.target.value)}
                    hint={nextCoins === null ? 'Enter a whole number 0 or more.' : changeHint(nextCoins, user.coins, 'coins')}
                    error={editCoins !== '' && nextCoins === null ? 'Invalid amount' : undefined}
                  />
                  <Field
                    label={`Beans — now ${user.beans.toLocaleString()}`}
                    type="number"
                    min={0}
                    step={1}
                    value={editBeans}
                    onChange={(e) => setEditBeans(e.target.value)}
                    hint={nextBeans === null ? 'Enter a whole number 0 or more.' : changeHint(nextBeans, user.beans, 'beans')}
                    error={editBeans !== '' && nextBeans === null ? 'Invalid amount' : undefined}
                  />
                </div>
                <Button
                  size="sm"
                  loading={busy}
                  style={{ marginTop: 10 }}
                  disabled={nextCoins === null || nextBeans === null || (coinsDelta === 0 && beansDelta === 0)}
                  onClick={() =>
                    void act(
                      () =>
                        post(`/v1/admin/users/${user.id}/wallet`, {
                          coins: coinsDelta,
                          diamonds: 0,
                          beans: beansDelta,
                        }),
                      'Balance updated.',
                    )
                  }
                >
                  Save coins & beans
                </Button>
              </Card>
              </div>
            ) : null}

            {can('finance.manage_store') ? (
              <div className="accounts-span-2">
                <AssignFrameCard userId={user.id} />
              </div>
            ) : null}

            <Card title="Moderation">
              <div className="accounts-actions">
                {can('mod.ban_user') ? (
                  user.banned || user.state === 2 ? (
                    <Button
                      size="sm"
                      variant="secondary"
                      loading={busy}
                      onClick={() => void act(() => post(`/v1/admin/users/${user.id}/unban`, {}), 'User unbanned.')}
                    >
                      Unban account
                    </Button>
                  ) : (
                    <>
                      <Field
                        label="Ban reason"
                        value={banReason}
                        onChange={(e) => setBanReason(e.target.value)}
                        placeholder="Optional"
                      />
                      <Button
                        size="sm"
                        variant="danger"
                        loading={busy}
                        onClick={() =>
                          void act(
                            () => post(`/v1/admin/users/${user.id}/ban`, { reason: banReason || 'Banned by admin' }),
                            'User banned.',
                          )
                        }
                      >
                        Ban account
                      </Button>
                    </>
                  )
                ) : null}

                <Button
                  size="sm"
                  variant="secondary"
                  loading={busy}
                  onClick={() =>
                    void act(
                      () => patch(`/v1/admin/users/${user.id}/screenshots`, { allow: !user.allow_screenshots }),
                      user.allow_screenshots ? 'Screenshots disallowed.' : 'Screenshots allowed.',
                    )
                  }
                >
                  {user.allow_screenshots ? 'Disallow screenshots' : 'Allow screenshots'}
                </Button>
              </div>
              {user.ban_reason ? <p className="muted" style={{ fontSize: 12, marginBottom: 0 }}>Ban note: {user.ban_reason}</p> : null}
            </Card>
          </div>

          <Card title={`Devices (${devices.length})`}>
            {devices.length === 0 ? (
              <p className="muted" style={{ margin: 0 }}>
                No devices linked.
              </p>
            ) : (
              <div className="accounts-devices">
                {devices.map((d) => (
                  <div key={d.device_id} className="accounts-device">
                    <div>
                      <strong>
                        {platformLabel(d.platform)}
                        {d.model ? ` · ${d.model}` : ''}
                      </strong>
                      <div className="muted">
                        {d.key_hash_prefix}… · {d.account_count} accounts on this device
                        {d.banned ? ' · banned' : ''}
                      </div>
                    </div>
                    <div className="accounts-device-btns">
                      <Button size="sm" variant="ghost" onClick={() => void openDeviceUsers(d)}>
                        View accounts
                      </Button>
                      {can('mod.ban_device') ? (
                        d.banned ? (
                          <Button
                            size="sm"
                            variant="secondary"
                            loading={busy}
                            onClick={() =>
                              void act(() => post(`/v1/admin/devices/${d.device_id}/unban`, {}), 'Device unbanned.')
                            }
                          >
                            Unban device
                          </Button>
                        ) : (
                          <Button
                            size="sm"
                            variant="danger"
                            loading={busy}
                            onClick={() =>
                              void act(
                                () => post(`/v1/admin/devices/${d.device_id}/ban`, { reason: 'Banned from admin' }),
                                'Device banned.',
                              )
                            }
                          >
                            Ban device
                          </Button>
                        )
                      ) : null}
                    </div>
                  </div>
                ))}
              </div>
            )}

            {deviceUsers ? (
              <div className="accounts-device-users">
                <div className="accounts-device-users-head">
                  <strong>{deviceTitle}</strong>
                  <Button size="sm" variant="ghost" onClick={() => setDeviceUsers(null)}>
                    Close
                  </Button>
                </div>
                <ul className="accounts-device-user-list">
                  {deviceUsers.map((u) => (
                    <li key={u.id}>
                      <button
                        type="button"
                        className="accounts-device-user"
                        onClick={() =>
                          void loadUser({
                            id: u.id,
                            username: u.username,
                            full_name: u.full_name,
                            avatar_url: u.avatar_url,
                            email: '',
                            phone: '',
                            gender: 0,
                            state: u.state,
                            banned: u.state === 2,
                            follower_count: 0,
                            following_count: 0,
                            coins: 0,
                            diamonds: 0,
                            beans: 0,
                            allow_screenshots: true,
                            video_count: 0,
                            post_count: 0,
                            role_slugs: [],
                            role_names: [],
                            referral_codes: [],
                            device_count: 0,
                            max_device_accounts: 0,
                            created_at: new Date().toISOString(),
                          })
                        }
                      >
                        <span>
                          <strong>@{u.username}</strong>
                          <span className="muted"> {u.full_name}</span>
                        </span>
                        <span className={`status-pill ${u.state === 2 ? 'off' : 'on'}`}>
                          {u.state === 2 ? 'Banned' : u.state === 3 ? 'Deleted' : 'Active'}
                        </span>
                      </button>
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}
          </Card>
        </div>
      )}

      {diamondOpen && user ? (
        <div
          className="admin-modal-backdrop"
          role="presentation"
          onClick={() => setDiamondOpen(false)}
        >
          <div
            className="admin-modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="diamond-modal-title"
            onClick={(e) => e.stopPropagation()}
          >
            <h2 id="diamond-modal-title">Edit diamonds</h2>
            <p className="muted" style={{ marginTop: 0, fontSize: 13 }}>
              Current balance is {user.diamonds.toLocaleString()} diamonds. Raise to add, lower to remove.
            </p>
            <Field
              label="Diamonds"
              type="number"
              min={0}
              step={1}
              value={editDiamonds}
              onChange={(e) => setEditDiamonds(e.target.value)}
              hint={
                nextDiamonds === null
                  ? 'Enter a whole number 0 or more.'
                  : changeHint(nextDiamonds, user.diamonds, 'diamonds')
              }
              error={editDiamonds !== '' && nextDiamonds === null ? 'Invalid amount' : undefined}
            />
            <div className="admin-modal-actions">
              <Button size="sm" variant="ghost" onClick={() => setDiamondOpen(false)}>
                Cancel
              </Button>
              <Button
                size="sm"
                loading={busy}
                disabled={nextDiamonds === null || diamondsDelta === 0}
                onClick={() =>
                  void act(
                    () =>
                      post(`/v1/admin/users/${user.id}/wallet`, {
                        coins: 0,
                        diamonds: diamondsDelta,
                        beans: 0,
                      }),
                    'Diamonds updated.',
                  ).then((saved) => {
                    if (saved) setDiamondOpen(false)
                  })
                }
              >
                Save diamonds
              </Button>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  )
}
