import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { get, patch, post } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

type Hit = {
  id: string
  username: string
  full_name: string
  avatar_url: string
  state: number
  banned: boolean
  ban_reason?: string
  coins: number
  diamonds: number
  beans: number
  allow_screenshots: boolean
}

type Device = {
  device_id: string
  platform: number
  model: string
  key_hash_prefix: string
  account_count: number
  banned: boolean
}

type DeviceUser = {
  id: string
  username: string
  full_name: string
  avatar_url: string
  state: number
}

type FrameCat = { id: string; title: string }

type FrameItemRow = {
  item: { id: string; category_id: string; kind: string; title: string; preview_key: string }
  prices: Array<{ days: number }>
}

type ListResp<T> = { items: T[] }

const frameDayLabel = (d: number) =>
  d === 0 ? 'Permanent' : d === 1 ? '1 day' : d === 7 ? '1 week' : d === 30 ? '1 month' : d === 90 ? '3 months' : `${d} days`

const itemKindLabel = (k: string) =>
  k === 'frame' ? 'Frame' : k === 'vip' ? 'VIP' : k === 'entrance' ? 'Entrance' : k === 'bubble' ? 'Bubble' : k === 'badge' ? 'Badge' : k || 'Frame'

const platformLabel = (p: number) => (['?', 'Android', 'iOS', 'Web'][p] ?? '?')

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

function useAccountHit() {
  const { id = '' } = useParams()
  const [user, setUser] = useState<Hit | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  const reload = useCallback(async () => {
    const r = await get<ListResp<Hit>>(`/v1/admin/users/search?q=${encodeURIComponent(id)}&limit=3`)
    if (!r.ok) {
      setError(r.message)
      setLoading(false)
      return
    }
    const hit = r.data.items?.find((x) => x.id === id)
    if (!hit) {
      setError('That account was not found.')
      setLoading(false)
      return
    }
    setError('')
    setUser(hit)
    setLoading(false)
  }, [id])

  useEffect(() => {
    setLoading(true)
    void reload()
  }, [reload])

  return { id, user, error, setError, loading, reload }
}

function ToolShell({ title, children }: { title: string; children: ReactNode }) {
  const { id = '' } = useParams()
  return (
    <div className="rates-page">
      <div className="rates-toolbar">
        <div className="page-head" style={{ marginBottom: 0 }}>
          <h1>{title}</h1>
        </div>
        <Link to={`/accounts?id=${id}`}>
          <Button size="sm" variant="secondary">
            Back
          </Button>
        </Link>
      </div>
      {children}
    </div>
  )
}

export function AccountBalancePage() {
  const { can } = useAuth()
  const { user, error, setError, loading, reload } = useAccountHit()
  const [coins, setCoins] = useState('')
  const [beans, setBeans] = useState('')
  const [diamonds, setDiamonds] = useState('')
  const [busy, setBusy] = useState(false)
  const [ok, setOk] = useState('')

  useEffect(() => {
    if (!user) return
    setCoins(String(user.coins))
    setBeans(String(user.beans))
    setDiamonds(String(user.diamonds))
  }, [user])

  if (loading) return <PageLoader label="Loading balance…" />
  if (!user) {
    return (
      <ToolShell title="Edit balance">
        <div className="err-banner">{error || 'Not found.'}</div>
      </ToolShell>
    )
  }

  const nextCoins = parseWhole(coins)
  const nextBeans = parseWhole(beans)
  const nextDiamonds = parseWhole(diamonds)
  const dCoins = nextCoins !== null ? nextCoins - user.coins : 0
  const dBeans = nextBeans !== null ? nextBeans - user.beans : 0
  const dDiamonds = nextDiamonds !== null ? nextDiamonds - user.diamonds : 0

  const save = async () => {
    if (!can('finance.adjust_wallet')) return
    setBusy(true)
    setError('')
    setOk('')
    const r = await post(`/v1/admin/users/${user.id}/wallet`, {
      coins: dCoins,
      diamonds: dDiamonds,
      beans: dBeans,
    })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk('Balance updated.')
    await reload()
  }

  return (
    <ToolShell title="Edit balance">
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      <Card>
        <p className="muted" style={{ marginTop: 0, fontSize: 13 }}>
          @{user.username} — raise a number to add, lower it to remove.
        </p>
        <div className="accounts-wallet-edit">
          <Field
            label={`Coins — now ${user.coins.toLocaleString()}`}
            type="number"
            min={0}
            value={coins}
            onChange={(e) => setCoins(e.target.value)}
            hint={nextCoins === null ? 'Whole number 0 or more.' : changeHint(nextCoins, user.coins, 'coins')}
          />
          <Field
            label={`Beans — now ${user.beans.toLocaleString()}`}
            type="number"
            min={0}
            value={beans}
            onChange={(e) => setBeans(e.target.value)}
            hint={nextBeans === null ? 'Whole number 0 or more.' : changeHint(nextBeans, user.beans, 'beans')}
          />
          <Field
            label={`Diamonds — now ${user.diamonds.toLocaleString()}`}
            type="number"
            min={0}
            value={diamonds}
            onChange={(e) => setDiamonds(e.target.value)}
            hint={nextDiamonds === null ? 'Whole number 0 or more.' : changeHint(nextDiamonds, user.diamonds, 'diamonds')}
          />
        </div>
        <Button
          size="sm"
          loading={busy}
          style={{ marginTop: 12 }}
          disabled={!can('finance.adjust_wallet') || nextCoins === null || nextBeans === null || nextDiamonds === null || (dCoins === 0 && dBeans === 0 && dDiamonds === 0)}
          onClick={() => void save()}
        >
          Save
        </Button>
      </Card>
    </ToolShell>
  )
}

export function AccountStorePage() {
  const { id = '' } = useParams()
  const { mediaBase } = useAuth()
  const { user, error, loading } = useAccountHit()
  const [cats, setCats] = useState<FrameCat[]>([])
  const [rows, setRows] = useState<FrameItemRow[]>([])
  const [catId, setCatId] = useState('')
  const [itemId, setItemId] = useState('')
  const [days, setDays] = useState('')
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

  if (loading) return <PageLoader label="Loading store…" />

  const inCat = rows.filter((r) => !catId || r.item.category_id === catId)
  const picked = rows.find((r) => r.item.id === itemId)
  const previewUrl = picked?.item.preview_key ? mediaUrl(mediaBase, picked.item.preview_key) : ''
  const effectiveDays = days === 'custom' ? Math.max(0, Number(customDays) || 0) : Number(days)

  const assign = async () => {
    if (!picked || days === '') return
    setBusy(true)
    setErr('')
    setMsg('')
    const r = await post(`/v1/admin/users/${id}/frame`, { item_id: picked.item.id, days: effectiveDays })
    setBusy(false)
    if (!r.ok) {
      setErr(r.message)
      return
    }
    setMsg(`Assigned “${picked.item.title}” for ${frameDayLabel(effectiveDays)}.`)
  }

  return (
    <ToolShell title="Assign store">
      {error ? <div className="err-banner">{error}</div> : null}
      {err ? <div className="err-banner">{err}</div> : null}
      {msg ? <div className="ok-banner">{msg}</div> : null}
      <Card>
        {user ? <p className="muted" style={{ marginTop: 0, fontSize: 13 }}>Grant a bag item to @{user.username}. Free — no coins move.</p> : null}
        <div className="accounts-stack-fields">
          <label className="field-label">
            Category
            <select className="accounts-select" value={catId} onChange={(e) => { setCatId(e.target.value); setItemId('') }}>
              <option value="">All categories</option>
              {cats.map((c) => (
                <option key={c.id} value={c.id}>{c.title}</option>
              ))}
            </select>
          </label>
          <label className="field-label">
            Item
            <select className="accounts-select" value={itemId} onChange={(e) => { setItemId(e.target.value); setDays('') }}>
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
            <select className="accounts-select" value={days} onChange={(e) => setDays(e.target.value)} disabled={!picked}>
              <option value="">Choose duration…</option>
              {(picked?.prices || []).map((p) => (
                <option key={p.days} value={String(p.days)}>{frameDayLabel(p.days)}</option>
              ))}
              <option value="custom">Custom days…</option>
            </select>
          </label>
          {days === 'custom' ? (
            <Field label="Days (0 = permanent)" type="number" min={0} value={customDays} onChange={(e) => setCustomDays(e.target.value)} />
          ) : null}
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 12, marginTop: 12 }}>
          {previewUrl ? <img src={previewUrl} alt="" style={{ width: 44, height: 44, borderRadius: '50%', objectFit: 'cover' }} /> : null}
          <Button size="sm" loading={busy} disabled={!picked || days === ''} onClick={() => void assign()}>
            Assign
          </Button>
        </div>
      </Card>
    </ToolShell>
  )
}

export function AccountModerationPage() {
  const { can } = useAuth()
  const { user, error, setError, loading, reload } = useAccountHit()
  const [banReason, setBanReason] = useState('')
  const [busy, setBusy] = useState(false)
  const [ok, setOk] = useState('')

  if (loading) return <PageLoader label="Loading moderation…" />
  if (!user) {
    return (
      <ToolShell title="Moderation">
        <div className="err-banner">{error || 'Not found.'}</div>
      </ToolShell>
    )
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
    await reload()
  }

  return (
    <ToolShell title="Moderation">
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      <Card>
        <p className="muted" style={{ marginTop: 0, fontSize: 13 }}>
          @{user.username}
          {user.ban_reason ? ` · Ban note: ${user.ban_reason}` : ''}
        </p>
        <div className="accounts-actions">
          {can('mod.ban_user') ? (
            user.banned || user.state === 2 ? (
              <Button size="sm" variant="secondary" loading={busy} onClick={() => void act(() => post(`/v1/admin/users/${user.id}/unban`, {}), 'User unbanned.')}>
                Unban account
              </Button>
            ) : (
              <>
                <Field label="Ban reason" value={banReason} onChange={(e) => setBanReason(e.target.value)} placeholder="Optional" />
                <Button
                  size="sm"
                  variant="danger"
                  loading={busy}
                  onClick={() => void act(() => post(`/v1/admin/users/${user.id}/ban`, { reason: banReason || 'Banned by admin' }), 'User banned.')}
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
      </Card>
    </ToolShell>
  )
}

export function AccountDevicesPage() {
  const { can } = useAuth()
  const { id, user, error, setError, loading, reload } = useAccountHit()
  const navigate = useNavigate()
  const [devices, setDevices] = useState<Device[]>([])
  const [deviceUsers, setDeviceUsers] = useState<DeviceUser[] | null>(null)
  const [deviceTitle, setDeviceTitle] = useState('')
  const [busy, setBusy] = useState(false)
  const [ok, setOk] = useState('')

  const loadDevices = useCallback(async () => {
    const d = await get<ListResp<Device>>(`/v1/admin/users/${id}/devices`)
    if (d.ok) setDevices(d.data.items || [])
  }, [id])

  useEffect(() => {
    void loadDevices()
  }, [loadDevices])

  if (loading) return <PageLoader label="Loading devices…" />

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
    await reload()
    await loadDevices()
  }

  return (
    <ToolShell title="Devices">
      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}
      <Card>
        {user ? <p className="muted" style={{ marginTop: 0, fontSize: 13 }}>@{user.username}</p> : null}
        {devices.length === 0 ? (
          <p className="muted" style={{ margin: 0 }}>No devices linked.</p>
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
                    {d.key_hash_prefix}… · {d.account_count} accounts
                    {d.banned ? ' · banned' : ''}
                  </div>
                </div>
                <div className="accounts-device-btns">
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => {
                      void (async () => {
                        setDeviceTitle(`${platformLabel(d.platform)} ${d.model || ''}`)
                        const r = await get<ListResp<DeviceUser>>(`/v1/admin/devices/${d.device_id}/users`)
                        if (!r.ok) {
                          setError(r.message)
                          return
                        }
                        setDeviceUsers(r.data.items || [])
                      })()
                    }}
                  >
                    View accounts
                  </Button>
                  {can('mod.ban_device') ? (
                    d.banned ? (
                      <Button size="sm" variant="secondary" loading={busy} onClick={() => void act(() => post(`/v1/admin/devices/${d.device_id}/unban`, {}), 'Device unbanned.')}>
                        Unban
                      </Button>
                    ) : (
                      <Button size="sm" variant="danger" loading={busy} onClick={() => void act(() => post(`/v1/admin/devices/${d.device_id}/ban`, { reason: 'Banned from admin' }), 'Device banned.')}>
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
              <Button size="sm" variant="ghost" onClick={() => setDeviceUsers(null)}>Close</Button>
            </div>
            <ul className="accounts-device-user-list">
              {deviceUsers.map((u) => (
                <li key={u.id}>
                  <button type="button" className="accounts-device-user" onClick={() => navigate(`/accounts?id=${u.id}`)}>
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
    </ToolShell>
  )
}
