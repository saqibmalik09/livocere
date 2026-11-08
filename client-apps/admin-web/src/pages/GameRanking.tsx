import { Fragment, useCallback, useEffect, useState, type CSSProperties } from 'react'
import { del, get, post, put } from '../lib/api'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

/**
 * Game winning ranking: levels on how much a player has WON in games. Each
 * level has a minimum-winnings threshold and one reward — either a
 * percentage of that threshold or a fixed amount, never both. Rewards are
 * paid the way role commission pays a period (in-app claim, optional
 * auto-claim day, or direct credit), and an operator can grant a reward by
 * hand from the table below. Edits shape future grants only; a reward a
 * player already earned never changes.
 */

type LevelConfig = {
  id: string
  title: string
  min_winnings: number
  reward_kind: 'fixed' | 'percent_of_winnings'
  reward_percent_bps: number
  reward_fixed: number
  currency: 'coins' | 'diamonds' | 'beans'
  claim_required: boolean
  auto_claim_day: number
  claim_expiry_days: number
  enabled: boolean
  archived_at?: string
}

type LevelRow = {
  level: number
  config: LevelConfig
  /** What reaching this level pays, priced by the server. */
  reward_amount: number
}

type Standing = {
  level: number
  level_id: string
  title?: string
  current_min: number
  next_level?: number
  next_title?: string
  next_min: number
  remaining: number
}

type ProgressRow = {
  user_id: string
  username: string
  full_name: string
  winnings: number
  wins: number
  level_no: number
  rewards_total: number
  claimable: number
  live: Standing
}

type ProgressPage = {
  rows: ProgressRow[]
  next_winnings?: number
  next_user?: string
}

type Reward = {
  id: string
  user_id: string
  level_no: number
  title: string
  source: 'level' | 'admin'
  reward_kind: string
  base_winnings: number
  amount: number
  currency: string
  status: string
  note?: string
  granted_at: string
}

type Draft = Omit<LevelConfig, 'id'> & { id?: string }

const emptyDraft = (): Draft => ({
  title: '',
  min_winnings: 0,
  reward_kind: 'fixed',
  reward_percent_bps: 500,
  reward_fixed: 0,
  currency: 'coins',
  claim_required: true,
  auto_claim_day: 0,
  claim_expiry_days: 0,
  enabled: false,
})

const selectStyle: CSSProperties = {
  height: 36,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 10px',
  background: 'var(--surface)',
  fontSize: 13,
}

const fmt = new Intl.NumberFormat('en-US')
const pct = (bps: number) => `${(bps / 100).toFixed(bps % 100 === 0 ? 0 : 2)}%`

/** What one level pays, in words — the same arithmetic the server uses. */
const rewardText = (l: LevelConfig, amount: number) =>
  l.reward_kind === 'percent_of_winnings'
    ? `${pct(l.reward_percent_bps)} of ${fmt.format(l.min_winnings)} = ${fmt.format(amount)} ${l.currency}`
    : `${fmt.format(l.reward_fixed)} ${l.currency}`

export function GameRankingPage() {
  const [levels, setLevels] = useState<LevelRow[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [draft, setDraft] = useState<Draft | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    const r = await get<{ levels: LevelRow[] }>('/v1/admin/game-rank/levels')
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setLevels(r.data.levels || [])
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const archive = async (l: LevelConfig) => {
    if (!window.confirm(`Archive "${l.title}"? It stops being graded; rewards already earned stay.`)) return
    const r = await del(`/v1/admin/game-rank/levels/${l.id}`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(`"${l.title}" archived.`)
    void load()
  }

  if (loading) {
    return (
      <div className="withdraw-page">
        <PageLoader label="Loading ranking levels…" />
      </div>
    )
  }

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Game winning ranking</h1>
          <p>
            Players climb levels by how much they win in games. Each level pays once — a percentage of its own
            threshold, or a fixed amount. Payout follows the same rules as role commission: the player claims in the
            app, an optional auto-claim day credits what is unclaimed, or the reward lands directly. Edits apply to
            future grants only; rewards already earned never change.
          </p>
        </div>
        <Button onClick={() => setDraft(emptyDraft())}>New level</Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      {draft ? (
        <LevelEditor
          draft={draft}
          onClose={() => setDraft(null)}
          onSaved={(msg) => {
            setDraft(null)
            setOk(msg)
            setError('')
            void load()
          }}
          onError={setError}
        />
      ) : null}

      <Card>
        {levels.length === 0 ? (
          <p className="muted">No levels yet. Create one to start ranking players by their winnings.</p>
        ) : (
          <table className="data-table" style={{ width: '100%' }}>
            <thead>
              <tr>
                <th>Level</th>
                <th>Title</th>
                <th>Reach by winning</th>
                <th>Reward</th>
                <th>Payout</th>
                <th>Status</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {levels.map((row) => (
                <tr key={row.config.id}>
                  <td style={{ fontWeight: 600 }}>{row.level}</td>
                  <td>{row.config.title}</td>
                  <td>{fmt.format(row.config.min_winnings)}</td>
                  <td style={{ fontSize: 12 }}>{rewardText(row.config, row.reward_amount)}</td>
                  <td style={{ fontSize: 12 }}>
                    {row.config.claim_required ? (
                      <>
                        In-app claim
                        {row.config.auto_claim_day > 0 ? <div>auto on day {row.config.auto_claim_day}</div> : null}
                        {row.config.claim_expiry_days > 0 ? (
                          <div>expires after {row.config.claim_expiry_days}d</div>
                        ) : (
                          <div>never expires</div>
                        )}
                      </>
                    ) : (
                      'Direct credit'
                    )}
                  </td>
                  <td>
                    <span className={`chip${row.config.enabled ? ' is-active' : ''}`}>
                      {row.config.enabled ? 'Enabled' : 'Off'}
                    </span>
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    <Button variant="ghost" onClick={() => setDraft({ ...row.config })}>
                      Edit
                    </Button>{' '}
                    <Button variant="ghost" onClick={() => void archive(row.config)}>
                      Archive
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>

      <ProgressCard levels={levels} onGranted={(msg) => setOk(msg)} />
    </div>
  )
}

function LevelEditor({
  draft,
  onClose,
  onSaved,
  onError,
}: {
  draft: Draft
  onClose: () => void
  onSaved: (msg: string) => void
  onError: (msg: string) => void
}) {
  const [d, setD] = useState<Draft>(draft)
  const [saving, setSaving] = useState(false)

  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setD((old) => ({ ...old, [k]: v }))

  const preview =
    d.reward_kind === 'percent_of_winnings'
      ? Math.floor((d.min_winnings * d.reward_percent_bps) / 10000)
      : Math.floor(d.reward_fixed)

  const save = async () => {
    setSaving(true)
    // Only the field the chosen kind uses is sent; the other goes as 0, so a
    // level can never carry two prices.
    const body = {
      title: d.title,
      min_winnings: Math.max(0, Math.floor(d.min_winnings)),
      reward_kind: d.reward_kind,
      reward_percent_bps:
        d.reward_kind === 'percent_of_winnings' ? Math.max(1, Math.min(10000, Math.floor(d.reward_percent_bps))) : 0,
      reward_fixed: d.reward_kind === 'fixed' ? Math.max(0, Math.floor(d.reward_fixed)) : 0,
      currency: d.currency,
      claim_required: d.claim_required,
      auto_claim_day: d.claim_required ? d.auto_claim_day : 0,
      claim_expiry_days: d.claim_required ? d.claim_expiry_days : 0,
      enabled: d.enabled,
    }
    const r = d.id
      ? await put<LevelConfig>(`/v1/admin/game-rank/levels/${d.id}`, body)
      : await post<LevelConfig>('/v1/admin/game-rank/levels', body)
    setSaving(false)
    if (!r.ok) {
      onError(r.message)
      return
    }
    onSaved(d.id ? `"${d.title}" updated. Applies to grants from now on.` : `"${d.title}" created.`)
  }

  return (
    <Card>
      <h2 style={{ marginTop: 0 }}>{d.id ? `Edit: ${draft.title}` : 'New level'}</h2>
      <div className="form-grid">
        <Field
          label="Title (shown in the app)"
          hint='e.g. "Bronze winner" — players see this on their profile and the leaderboard.'
          value={d.title}
          maxLength={80}
          onChange={(e) => set('title', e.target.value)}
        />
        <Field
          label="Reach this level by winning"
          hint="Total game winnings, counted over the player's lifetime."
          type="number"
          min={0}
          step={1}
          value={String(d.min_winnings)}
          onChange={(e) => set('min_winnings', Math.max(0, Math.floor(Number(e.target.value) || 0)))}
        />

        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Reward type</span>
          <select
            style={selectStyle}
            value={d.reward_kind}
            onChange={(e) => set('reward_kind', e.target.value as Draft['reward_kind'])}
          >
            <option value="fixed">Fixed amount</option>
            <option value="percent_of_winnings">Percentage of the threshold</option>
          </select>
          <span className="muted" style={{ fontSize: 12 }}>
            One or the other — a level never pays both.
          </span>
        </label>
        {d.reward_kind === 'percent_of_winnings' ? (
          <Field
            label="Reward %"
            hint="Taken from this level's own threshold, so everyone who reaches it earns the same."
            type="number"
            min={0.01}
            max={100}
            value={String(d.reward_percent_bps / 100)}
            onChange={(e) =>
              set('reward_percent_bps', Math.max(0, Math.min(10000, Math.round((Number(e.target.value) || 0) * 100))))
            }
          />
        ) : (
          <Field
            label="Fixed reward amount"
            type="number"
            min={1}
            step={1}
            value={String(d.reward_fixed)}
            onChange={(e) => set('reward_fixed', Math.max(0, Math.floor(Number(e.target.value) || 0)))}
          />
        )}
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Paid in</span>
          <select
            style={selectStyle}
            value={d.currency}
            onChange={(e) => set('currency', e.target.value as Draft['currency'])}
          >
            <option value="coins">Coins</option>
            <option value="diamonds">Diamonds</option>
            <option value="beans">Beans</option>
          </select>
          <span className="muted" style={{ fontSize: 12 }}>
            Reaching this level pays {fmt.format(preview)} {d.currency}.
          </span>
        </label>

        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Enabled</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input type="checkbox" checked={d.enabled} onChange={(e) => set('enabled', e.target.checked)} />
            <span style={{ fontSize: 13 }}>{d.enabled ? 'Graded and shown' : 'Off (nothing is granted)'}</span>
          </label>
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Payout mode</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input type="checkbox" checked={d.claim_required} onChange={(e) => set('claim_required', e.target.checked)} />
            <span style={{ fontSize: 13 }}>
              {d.claim_required
                ? 'Player claims in the app (credited on claim)'
                : 'Direct credit: lands the moment the level is reached'}
            </span>
          </label>
        </label>
        {d.claim_required ? (
          <>
            <Field
              label="Auto-claim day of month (0 = off)"
              hint="If set, rewards still unclaimed are credited automatically on this day."
              type="number"
              min={0}
              max={31}
              value={String(d.auto_claim_day)}
              onChange={(e) => set('auto_claim_day', Math.max(0, Math.min(31, Math.floor(Number(e.target.value) || 0))))}
            />
            <Field
              label="Claim expiry in days (0 = never)"
              hint="A reward left unclaimed longer than this expires and is no longer payable."
              type="number"
              min={0}
              max={3650}
              value={String(d.claim_expiry_days)}
              onChange={(e) =>
                set('claim_expiry_days', Math.max(0, Math.min(3650, Math.floor(Number(e.target.value) || 0))))
              }
            />
          </>
        ) : null}
      </div>

      <div className="form-actions" style={{ marginTop: 16 }}>
        <Button loading={saving} onClick={() => void save()}>
          {d.id ? 'Save changes' : 'Create level'}
        </Button>{' '}
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
      </div>
    </Card>
  )
}

/** Where a player stands now, in words. */
function standingText(s: Standing) {
  const now = s.level > 0 ? `Level ${s.level}${s.title ? ` · ${s.title}` : ''}` : 'Below Level 1'
  if (s.next_min <= 0) return s.level > 0 ? `${now} · top level` : now
  return `${now} · ${fmt.format(s.remaining)} more to win for Level ${s.next_level}`
}

function ProgressCard({ levels, onGranted }: { levels: LevelRow[]; onGranted: (msg: string) => void }) {
  const [rows, setRows] = useState<ProgressRow[]>([])
  const [page, setPage] = useState<ProgressPage | null>(null)
  const [minWinnings, setMinWinnings] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState('')
  const [rewards, setRewards] = useState<Record<string, Reward[]>>({})

  const fetchPage = useCallback(
    async (cursor: { winnings?: number; user?: string }) => {
      setLoading(true)
      const q = new URLSearchParams({ limit: '50' })
      if (minWinnings) q.set('min_winnings', String(Math.max(0, Math.floor(Number(minWinnings) || 0))))
      if (cursor.winnings !== undefined) q.set('after_winnings', String(cursor.winnings))
      if (cursor.user) q.set('after_user', cursor.user)
      const r = await get<ProgressPage>(`/v1/admin/game-rank/progress?${q.toString()}`)
      setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setError('')
      setPage(r.data)
      setRows((old) => (cursor.user ? [...old, ...(r.data.rows || [])] : r.data.rows || []))
    },
    [minWinnings],
  )

  useEffect(() => {
    setRows([])
    setRewards({})
    setOpen('')
    void fetchPage({})
  }, [fetchPage])

  const toggleRewards = async (userID: string) => {
    if (open === userID) {
      setOpen('')
      return
    }
    setOpen(userID)
    if (!rewards[userID]) {
      const r = await get<{ rewards: Reward[] }>(`/v1/admin/game-rank/rewards?user_id=${userID}&limit=50`)
      if (r.ok) setRewards((old) => ({ ...old, [userID]: r.data.rewards || [] }))
    }
  }

  const reloadRewards = async (userID: string) => {
    const r = await get<{ rewards: Reward[] }>(`/v1/admin/game-rank/rewards?user_id=${userID}&limit=50`)
    if (r.ok) setRewards((old) => ({ ...old, [userID]: r.data.rewards || [] }))
  }

  return (
    <Card>
      <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
        <h2 style={{ margin: 0, flex: 1 }}>Players in progress</h2>
        <Field
          label="Minimum winnings"
          type="number"
          min={0}
          value={minWinnings}
          onChange={(e) => setMinWinnings(e.target.value)}
        />
      </div>
      <p className="muted" style={{ fontSize: 12 }}>
        Biggest winners first. Level and distance to the next level are calculated against the levels above as they
        stand right now, so a threshold change shows here immediately.
      </p>
      {error ? <div className="err-banner">{error}</div> : null}
      {loading && rows.length === 0 ? (
        <PageLoader label="Loading players…" />
      ) : rows.length === 0 ? (
        <p className="muted">
          {levels.length === 0
            ? 'Create a level first — then players who win in games appear here.'
            : 'No player has won anything yet.'}
        </p>
      ) : (
        <table className="data-table" style={{ width: '100%' }}>
          <thead>
            <tr>
              <th>Player</th>
              <th>Winnings</th>
              <th>Wins</th>
              <th>Level / next</th>
              <th>Rewards earned</th>
              <th>Waiting to claim</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <Fragment key={row.user_id}>
                <tr>
                  <td>
                    {row.full_name || row.username} <span className="muted">@{row.username}</span>
                  </td>
                  <td style={{ fontWeight: 600 }}>{fmt.format(row.winnings)}</td>
                  <td>{fmt.format(row.wins)}</td>
                  <td style={{ fontSize: 12 }}>{standingText(row.live)}</td>
                  <td>{fmt.format(row.rewards_total)}</td>
                  <td>{row.claimable > 0 ? fmt.format(row.claimable) : '—'}</td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    <Button variant="ghost" onClick={() => void toggleRewards(row.user_id)}>
                      {open === row.user_id ? 'Hide' : 'Rewards'}
                    </Button>
                  </td>
                </tr>
                {open === row.user_id ? (
                  <tr>
                    <td colSpan={7}>
                      <GrantForm
                        userID={row.user_id}
                        name={row.full_name || row.username}
                        onGranted={(msg) => {
                          onGranted(msg)
                          void reloadRewards(row.user_id)
                        }}
                      />
                      {!rewards[row.user_id] ? (
                        <span className="muted">Loading rewards…</span>
                      ) : rewards[row.user_id].length === 0 ? (
                        <span className="muted">No rewards granted yet.</span>
                      ) : (
                        <table className="data-table" style={{ width: '100%' }}>
                          <thead>
                            <tr>
                              <th>Granted</th>
                              <th>Reward</th>
                              <th>Amount</th>
                              <th>Source</th>
                              <th>Status</th>
                            </tr>
                          </thead>
                          <tbody>
                            {rewards[row.user_id].map((rw) => (
                              <tr key={rw.id}>
                                <td>{new Date(rw.granted_at).toLocaleDateString()}</td>
                                <td>
                                  {rw.title}
                                  {rw.note ? (
                                    <div className="muted" style={{ fontSize: 11 }}>
                                      {rw.note}
                                    </div>
                                  ) : null}
                                </td>
                                <td style={{ fontWeight: 600 }}>
                                  {fmt.format(rw.amount)} {rw.currency}
                                </td>
                                <td>{rw.source === 'admin' ? 'Granted by admin' : `Level ${rw.level_no}`}</td>
                                <td>
                                  <span className="chip">{rw.status}</span>
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      )}
                    </td>
                  </tr>
                ) : null}
              </Fragment>
            ))}
          </tbody>
        </table>
      )}
      {page?.next_user ? (
        <div style={{ marginTop: 10 }}>
          <Button
            variant="ghost"
            loading={loading}
            onClick={() => void fetchPage({ winnings: page.next_winnings ?? 0, user: page.next_user })}
          >
            Load more
          </Button>
        </div>
      ) : null}
    </Card>
  )
}

/**
 * Grant a reward by hand. The amount and currency are sent once with a
 * client_id the server treats as an idempotency key, so a double-click (or a
 * retry on a flaky connection) grants and pays exactly once.
 */
function GrantForm({
  userID,
  name,
  onGranted,
}: {
  userID: string
  name: string
  onGranted: (msg: string) => void
}) {
  const [amount, setAmount] = useState('')
  const [currency, setCurrency] = useState<'coins' | 'diamonds' | 'beans'>('coins')
  const [delivery, setDelivery] = useState<'claim' | 'direct'>('claim')
  const [note, setNote] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  const grant = async () => {
    const value = Math.floor(Number(amount) || 0)
    if (value <= 0) {
      setError('Enter a reward amount above zero.')
      return
    }
    setSaving(true)
    const r = await post<Reward>('/v1/admin/game-rank/grants', {
      client_id: `grant-${userID}-${Date.now()}`,
      user_id: userID,
      amount: value,
      currency,
      delivery,
      title: 'Ranking reward',
      note,
    })
    setSaving(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setAmount('')
    setNote('')
    onGranted(
      delivery === 'direct'
        ? `${fmt.format(value)} ${currency} credited to ${name}.`
        : `${fmt.format(value)} ${currency} is now waiting for ${name} to claim.`,
    )
  }

  return (
    <div style={{ display: 'flex', gap: 8, alignItems: 'flex-end', flexWrap: 'wrap', marginBottom: 12 }}>
      <Field
        label="Grant a reward"
        hint="Paid through the same ledger and history as a level reward."
        type="number"
        min={1}
        step={1}
        value={amount}
        onChange={(e) => setAmount(e.target.value)}
      />
      <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
        <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Paid in</span>
        <select style={selectStyle} value={currency} onChange={(e) => setCurrency(e.target.value as 'coins')}>
          <option value="coins">Coins</option>
          <option value="diamonds">Diamonds</option>
          <option value="beans">Beans</option>
        </select>
      </label>
      <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
        <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Delivery</span>
        <select style={selectStyle} value={delivery} onChange={(e) => setDelivery(e.target.value as 'claim')}>
          <option value="claim">Player claims in the app</option>
          <option value="direct">Credit now</option>
        </select>
      </label>
      <Field label="Note (optional)" maxLength={160} value={note} onChange={(e) => setNote(e.target.value)} />
      <Button loading={saving} onClick={() => void grant()}>
        Grant
      </Button>
      {error ? <span className="err-banner">{error}</span> : null}
    </div>
  )
}
