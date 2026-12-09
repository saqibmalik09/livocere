import { Fragment, useCallback, useEffect, useState, type CSSProperties } from 'react'
import { del, get, post, put } from '../lib/api'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

/**
 * PK winning ranking: stages on Random-PK wins. A stage is "cleared" when
 * the host crosses its `wins_at_least` (wins in the current cycle). Eligibility
 * is enforced server-side: Random PK (not Friend), full 5-minute duration,
 * win (not loss or draw), AND gift gates per stage — minimum diamonds
 * received net of the gift split, AND gross coins sent during the fight.
 *
 * Stages pay on a cycle (default: one live-time day): one reward per host
 * per day, for the highest stage they reached, granted when the day closes.
 * Tomorrow starts at Stage 1. Rewards credit through the same ledger path
 * as game-ranking, so a double-tap pays exactly once.
 *
 * Edits reshape future grants only. A reward a player already earned keeps
 * its original amount and status.
 */

type LevelConfig = {
  id: string
  level_no: number
  title: string
  wins_at_least: number
  reward_coins: number
  reward_currency: string
  min_received_coins: number
  min_sent_coins: number
  claim_required: boolean
  claim_expiry_days: number
  enabled: boolean
  archived_at?: string
}

type Standing = {
  level: number
  level_id: string
  title?: string
  current_wins: number
  next_level?: number
  next_title?: string
  next_wins: number
  remaining: number
}

type Match = {
  id: string
  opponent_id: string
  opponent_username?: string
  opponent_name?: string
  result: string
  counted: boolean
  skip_reason?: string
  reason_text: string
  elapsed_sec: number
  duration_sec: number
  received_diamonds: number
  sent_coins: number
  received_coins: number
  won_at: string
  won_at_ms: number
}

type ProgressRow = {
  user_id: string
  username: string
  full_name: string
  lifetime_wins: number
  monthly_wins: number
  streak_days: number
  best_streak_days: number
  level_no: number
  rewards_total: number
  claimable: number
  live: Standing
  last_match?: Match
}

type ProgressPage = {
  rows: ProgressRow[]
  next_wins?: number
  next_user?: string
}

type Reward = {
  id: string
  user_id: string
  level_no: number
  title: string
  source: 'level' | 'admin'
  amount: number
  currency: string
  status: string
  note?: string
  granted_at: string
}

type Draft = Omit<LevelConfig, 'id' | 'archived_at'> & { id?: string }

const emptyDraft = (next: number): Draft => ({
  level_no: next,
  title: '',
  wins_at_least: 0,
  reward_coins: 0,
  reward_currency: 'coins',
  min_received_coins: 4500,
  min_sent_coins: 0,
  claim_required: false,
  claim_expiry_days: 0,
  enabled: true,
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

const standingText = (s: Standing) => {
  const now = s.level > 0 ? `Stage ${s.level}${s.title ? ` · ${s.title}` : ''}` : 'Below Stage 1'
  if (s.next_wins <= 0) return s.level > 0 ? `${now} · top stage` : now
  return `${now} · ${fmt.format(s.remaining)} more wins for Stage ${s.next_level}`
}

const matchResultLabel = (result: string) => {
  switch (result) {
    case 'win':
      return 'Win'
    case 'loss':
      return 'Loss'
    case 'draw':
      return 'Draw'
    case 'cancelled':
      return 'Cancelled'
    default:
      return result || '—'
  }
}

function MatchLog({ rows }: { rows?: Match[] }) {
  if (!rows) {
    return (
      <p className="muted" style={{ fontSize: 12 }}>
        Loading matches…
      </p>
    )
  }
  if (rows.length === 0) {
    return (
      <p className="muted" style={{ fontSize: 12 }}>
        No Random PKs recorded yet for this host.
      </p>
    )
  }
  return (
    <table className="data-table" style={{ width: '100%', marginBottom: 16 }}>
      <thead>
        <tr>
          <th>When</th>
          <th>Result</th>
          <th>Opponent</th>
          <th>Time</th>
          <th>Diamonds in</th>
          <th>Why</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((m) => (
          <tr key={m.id}>
            <td>{m.won_at ? new Date(m.won_at).toLocaleString() : '—'}</td>
            <td>
              {matchResultLabel(m.result)}
              <div className="muted" style={{ fontSize: 11 }}>
                {m.counted ? 'counted' : 'not counted'}
              </div>
            </td>
            <td>
              {m.opponent_name || m.opponent_username || m.opponent_id}
              {m.opponent_username ? <span className="muted"> @{m.opponent_username}</span> : null}
            </td>
            <td>
              {m.elapsed_sec}s / {m.duration_sec}s
            </td>
            <td>{fmt.format(m.received_diamonds)}</td>
            <td style={{ fontSize: 12 }}>{m.reason_text}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

export function PkRankingPage() {
  const [levels, setLevels] = useState<LevelConfig[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [draft, setDraft] = useState<Draft | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    const r = await get<{ levels: LevelConfig[] }>('/v1/admin/pk-rank/levels')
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
    const r = await del(`/v1/admin/pk-rank/levels/${l.id}`)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(`"${l.title}" archived.`)
    void load()
  }

  // The next natural level_no is max existing + 1, so an operator does not
  // have to think about where to slot a new stage.
  const nextLevelNo = (() => {
    let max = 0
    for (const l of levels) {
      if (l.level_no > max) max = l.level_no
    }
    return max + 1
  })()

  if (loading) {
    return (
      <div className="withdraw-page">
        <PageLoader label="Loading PK stages…" />
      </div>
    )
  }

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>PK winning ranking</h1>
          <p>
            Hosts climb stages by winning Random PKs. Only a full-duration Random PK win that
            also clears that stage&apos;s gift gates counts toward today&apos;s wins. A loss, a draw, an
            early End PK, an opponent leaving, or a gift-gate miss is still recorded on the
            host&apos;s profile and in Hosts in progress, with the reason it did not count. The
            ladder is daily by default: nothing pays out mid-day, and when the day ends each
            host is paid once for the highest stage they reached, then tomorrow starts at
            Stage 1. Rewards credit directly or wait as a claim, the same path as every other
            ledger reward. The payout policy below sets the day length and whether those
            grants land as coins, diamonds or beans — or stay on each stage&apos;s own wallet.
          </p>
        </div>
        <Button onClick={() => setDraft(emptyDraft(nextLevelNo))}>New stage</Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <PolicyCard onError={setError} onSaved={setOk} />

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
          <p className="muted">No stages yet. Create one to start grading PK wins.</p>
        ) : (
          <table className="data-table" style={{ width: '100%' }}>
            <thead>
              <tr>
                <th>Stage</th>
                <th>Title</th>
                <th>Reach by wins</th>
                <th>Gift gates</th>
                <th>Reward</th>
                <th>Payout</th>
                <th>Status</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {levels.map((row) => (
                <tr key={row.id}>
                  <td style={{ fontWeight: 600 }}>{row.level_no}</td>
                  <td>{row.title}</td>
                  <td>{fmt.format(row.wins_at_least)}</td>
                  <td style={{ fontSize: 12 }}>
                    <div>≥ {fmt.format(row.min_received_coins)} diamonds received (net)</div>
                    {row.min_sent_coins > 0 ? (
                      <div>≥ {fmt.format(row.min_sent_coins)} coins sent</div>
                    ) : (
                      <div className="muted">no sent gate</div>
                    )}
                  </td>
                  <td style={{ fontSize: 12 }}>
                    {fmt.format(row.reward_coins)} {row.reward_currency || 'coins'}
                  </td>
                  <td style={{ fontSize: 12 }}>
                    {row.claim_required ? (
                      <>
                        In-app claim
                        {row.claim_expiry_days > 0 ? (
                          <div>expires after {row.claim_expiry_days}d</div>
                        ) : (
                          <div>never expires</div>
                        )}
                      </>
                    ) : (
                      'Direct credit'
                    )}
                  </td>
                  <td>
                    <span className={`chip${row.enabled ? ' is-active' : ''}`}>
                      {row.enabled ? 'Enabled' : 'Off'}
                    </span>
                  </td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    <Button variant="ghost" onClick={() => setDraft({ ...row })}>
                      Edit
                    </Button>{' '}
                    <Button variant="ghost" onClick={() => void archive(row)}>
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

  const save = async () => {
    setSaving(true)
    const body = {
      level_no: Math.max(1, Math.floor(d.level_no)),
      title: d.title,
      wins_at_least: Math.max(1, Math.floor(d.wins_at_least)),
      reward_coins: Math.max(1, Math.floor(d.reward_coins)),
      reward_currency: d.reward_currency || 'coins',
      min_received_coins: Math.max(0, Math.floor(d.min_received_coins)),
      min_sent_coins: Math.max(0, Math.floor(d.min_sent_coins)),
      claim_required: d.claim_required,
      claim_expiry_days: d.claim_required ? Math.max(0, Math.min(3650, Math.floor(d.claim_expiry_days))) : 0,
      enabled: d.enabled,
    }
    const r = d.id
      ? await put<LevelConfig>(`/v1/admin/pk-rank/levels/${d.id}`, body)
      : await post<LevelConfig>('/v1/admin/pk-rank/levels', body)
    setSaving(false)
    if (!r.ok) {
      onError(r.message)
      return
    }
    onSaved(d.id ? `"${d.title}" updated. Applies to grants from now on.` : `"${d.title}" created.`)
  }

  return (
    <Card>
      <h2 style={{ marginTop: 0 }}>{d.id ? `Edit: ${draft.title}` : 'New stage'}</h2>
      <div className="form-grid">
        <Field
          label="Stage number"
          hint="Order on the ladder. Must be unique."
          type="number"
          min={1}
          max={100}
          value={String(d.level_no)}
          onChange={(e) => set('level_no', Math.max(1, Math.min(100, Math.floor(Number(e.target.value) || 0))))}
        />
        <Field
          label="Title"
          hint='e.g. "Stage 1" — hosts see this on their rank card.'
          value={d.title}
          maxLength={80}
          onChange={(e) => set('title', e.target.value)}
        />
        <Field
          label="Reach this stage at (cumulative wins)"
          hint="How many eligible Random-PK wins the host needs to clear this stage."
          type="number"
          min={1}
          step={1}
          value={String(d.wins_at_least)}
          onChange={(e) => set('wins_at_least', Math.max(1, Math.floor(Number(e.target.value) || 0)))}
        />
        <Field
          label="Reward amount"
          hint="Paid once, at the end of the cycle, if this is the highest stage the host reached."
          type="number"
          min={1}
          step={1}
          value={String(d.reward_coins)}
          onChange={(e) => set('reward_coins', Math.max(1, Math.floor(Number(e.target.value) || 0)))}
        />
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Paid in</span>
          <select
            style={selectStyle}
            value={d.reward_currency}
            onChange={(e) => set('reward_currency', e.target.value)}
          >
            <option value="coins">Coins</option>
            <option value="diamonds">Diamonds</option>
            <option value="beans">Beans</option>
          </select>
          <span className="muted" style={{ fontSize: 12 }}>
            Which wallet this stage credits when the payout policy is “each stage”.
            A coins / diamonds / beans policy overrides this at grant time.
          </span>
        </label>
        <Field
          label="Minimum diamonds received in the fight"
          hint="Net receive: what the host keeps after the gift split, not what the audience spent. 4,500 is the product default."
          type="number"
          min={0}
          step={1}
          value={String(d.min_received_coins)}
          onChange={(e) => set('min_received_coins', Math.max(0, Math.floor(Number(e.target.value) || 0)))}
        />
        <Field
          label="Minimum coins sent in the fight (0 = off)"
          hint="Gross gift coins senders on this host's side spent during the PK — sending carries no deduction. 0 keeps only the receiving gate."
          type="number"
          min={0}
          step={1}
          value={String(d.min_sent_coins)}
          onChange={(e) => set('min_sent_coins', Math.max(0, Math.floor(Number(e.target.value) || 0)))}
        />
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
            <input
              type="checkbox"
              checked={d.claim_required}
              onChange={(e) => set('claim_required', e.target.checked)}
            />
            <span style={{ fontSize: 13 }}>
              {d.claim_required
                ? 'Host claims in the app (credited on claim)'
                : 'Direct credit: lands the moment the stage is reached'}
            </span>
          </label>
        </label>
        {d.claim_required ? (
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
        ) : null}
      </div>

      <div className="form-actions" style={{ marginTop: 16 }}>
        <Button loading={saving} onClick={() => void save()}>
          {d.id ? 'Save changes' : 'Create stage'}
        </Button>{' '}
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
      </div>
    </Card>
  )
}

function ProgressCard({ levels, onGranted }: { levels: LevelConfig[]; onGranted: (msg: string) => void }) {
  const [rows, setRows] = useState<ProgressRow[]>([])
  const [page, setPage] = useState<ProgressPage | null>(null)
  const [minWins, setMinWins] = useState('')
  const [search, setSearch] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState('')
  const [rewards, setRewards] = useState<Record<string, Reward[]>>({})
  const [matches, setMatches] = useState<Record<string, Match[]>>({})

  const fetchPage = useCallback(
    async (cursor: { wins?: number; user?: string }) => {
      setLoading(true)
      const q = new URLSearchParams({ limit: '200' })
      if (minWins) q.set('min_wins', String(Math.max(0, Math.floor(Number(minWins) || 0))))
      if (search.trim()) q.set('q', search.trim())
      if (cursor.wins !== undefined) q.set('after_wins', String(cursor.wins))
      if (cursor.user) q.set('after_user', cursor.user)
      const r = await get<ProgressPage>(`/v1/admin/pk-rank/progress?${q.toString()}`)
      setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setError('')
      setPage(r.data)
      setRows((old) => (cursor.user ? [...old, ...(r.data.rows || [])] : r.data.rows || []))
    },
    [minWins, search],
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
      const r = await get<{ rewards: Reward[] }>(`/v1/admin/pk-rank/rewards?user_id=${userID}&limit=50`)
      if (r.ok) setRewards((old) => ({ ...old, [userID]: r.data.rewards || [] }))
    }
    if (!matches[userID]) {
      const r = await get<{ matches: Match[] }>(`/v1/admin/pk-rank/matches?user_id=${userID}&limit=50`)
      if (r.ok) setMatches((old) => ({ ...old, [userID]: r.data.matches || [] }))
    }
  }

  const reloadRewards = async (userID: string) => {
    const r = await get<{ rewards: Reward[] }>(`/v1/admin/pk-rank/rewards?user_id=${userID}&limit=50`)
    if (r.ok) setRewards((old) => ({ ...old, [userID]: r.data.rewards || [] }))
  }

  return (
    <Card>
      <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
        <h2 style={{ margin: 0, flex: 1 }}>Hosts in progress</h2>
        <Field
          label="Search host"
          placeholder="username or name"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <Field
          label="Minimum cycle wins"
          type="number"
          min={0}
          value={minWins}
          onChange={(e) => setMinWins(e.target.value)}
        />
      </div>
      <p className="muted" style={{ fontSize: 12 }}>
        Anyone who finished a PK is listed, including 0 counted wins. Search by username if the table is long. Open a
        row to see every finish (win, loss, draw, cancelled, Friend PK) and why it did or did not count toward today.
      </p>
      {error ? <div className="err-banner">{error}</div> : null}
      {loading && rows.length === 0 ? (
        <PageLoader label="Loading hosts…" />
      ) : rows.length === 0 ? (
        <p className="muted">
          {levels.length === 0
            ? 'Create a stage first — then hosts who win Random PKs appear here.'
            : search.trim()
              ? 'No host matches that search.'
              : 'No host has a recorded PK yet. Finish a Random or Friend PK after deploy and they appear here.'}
        </p>
      ) : (
        <table className="data-table" style={{ width: '100%' }}>
          <thead>
            <tr>
              <th>Host</th>
              <th>Today&apos;s wins</th>
              <th>This month</th>
              <th>Streak</th>
              <th>Stage / next</th>
              <th>Last match</th>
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
                  <td style={{ fontWeight: 600 }}>{fmt.format(row.lifetime_wins)}</td>
                  <td>{fmt.format(row.monthly_wins)}</td>
                  <td>
                    {row.streak_days > 0 ? `${row.streak_days}d` : '—'}
                    {row.best_streak_days > row.streak_days ? (
                      <div className="muted" style={{ fontSize: 11 }}>
                        best {row.best_streak_days}d
                      </div>
                    ) : null}
                  </td>
                  <td style={{ fontSize: 12 }}>{standingText(row.live)}</td>
                  <td style={{ fontSize: 12, maxWidth: 280 }}>
                    {row.last_match ? (
                      <>
                        <div>
                          {matchResultLabel(row.last_match.result)}
                          {row.last_match.counted ? ' · counted' : ' · not counted'}
                        </div>
                        <div className="muted" style={{ fontSize: 11 }}>
                          {row.last_match.reason_text}
                        </div>
                      </>
                    ) : (
                      '—'
                    )}
                  </td>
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
                    <td colSpan={9}>
                      <GrantForm
                        userID={row.user_id}
                        name={row.full_name || row.username}
                        onGranted={(msg) => {
                          onGranted(msg)
                          void reloadRewards(row.user_id)
                        }}
                      />
                      <MatchLog rows={matches[row.user_id]} />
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
                                <td>{rw.source === 'admin' ? 'Granted by admin' : `Stage ${rw.level_no}`}</td>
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
            onClick={() => void fetchPage({ wins: page.next_wins ?? 0, user: page.next_user })}
          >
            Load more
          </Button>
        </div>
      ) : null}
    </Card>
  )
}

const PAY_IN: { value: string; label: string }[] = [
  { value: 'stage', label: 'Each stage (own wallet)' },
  { value: 'coins', label: 'Coins' },
  { value: 'diamonds', label: 'Diamonds' },
  { value: 'beans', label: 'Beans' },
]

type PkRankSettings = {
  values: { enabled?: boolean; reward_currency?: string; cycle_days?: number }
  controls: { name: string; kind: string; label: string; help: string; options?: string[] }[]
}

/**
 * Operator policy for this ladder: on/off, how many days a climb lasts,
 * and which wallet cycle grants credit. Same keys as Settings → PK ranking.
 */
function PolicyCard({ onError, onSaved }: { onError: (msg: string) => void; onSaved: (msg: string) => void }) {
  const [enabled, setEnabled] = useState(true)
  const [currency, setCurrency] = useState('stage')
  const [cycleDays, setCycleDays] = useState(1)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    void (async () => {
      const r = await get<PkRankSettings>('/v1/admin/settings/pk-rank')
      setLoading(false)
      if (!r.ok) {
        onError(r.message)
        return
      }
      setEnabled(!!r.data.values?.enabled)
      setCurrency(r.data.values?.reward_currency || 'stage')
      const n = Number(r.data.values?.cycle_days)
      setCycleDays(Number.isFinite(n) && n >= 1 ? Math.min(366, Math.floor(n)) : 1)
    })()
  }, [onError])

  const save = async () => {
    setSaving(true)
    const days = Math.min(366, Math.max(1, Math.floor(Number(cycleDays) || 1)))
    const r = await put<PkRankSettings>('/v1/admin/settings/pk-rank', {
      enabled,
      reward_currency: currency,
      cycle_days: days,
    })
    setSaving(false)
    if (!r.ok) {
      onError(r.message)
      return
    }
    setEnabled(!!r.data.values?.enabled)
    setCurrency(r.data.values?.reward_currency || 'stage')
    const saved = Number(r.data.values?.cycle_days)
    setCycleDays(Number.isFinite(saved) && saved >= 1 ? Math.floor(saved) : days)
    const ladder =
      days === 1 ? 'daily (pay the highest stage at day end, Stage 1 tomorrow)' : `every ${days} days`
    onSaved(
      currency === 'stage'
        ? `Policy saved. Ladder is ${ladder}. Each stage still pays in its own wallet.`
        : `Policy saved. Ladder is ${ladder}. Grants now credit ${currency}. Already-paid rewards stay as they were.`,
    )
  }

  return (
    <div style={{ marginBottom: 16 }}>
    <Card>
      <h2 style={{ marginTop: 0 }}>Payout policy</h2>
      <p className="muted" style={{ marginTop: 0 }}>
        Applies to the next cycle grant. Changing this does not rewrite a reward a host
        already received.
      </p>
      {loading ? (
        <p className="muted">Loading policy…</p>
      ) : (
        <div className="form-grid">
          <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>PK ranking</span>
            <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
              <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
              <span style={{ fontSize: 13 }}>{enabled ? 'Enabled' : 'Off (no new wins graded, no cycle grant)'}</span>
            </label>
          </label>
          <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Ladder length (days)</span>
            <input
              type="number"
              min={1}
              max={366}
              step={1}
              value={cycleDays}
              onChange={(e) => setCycleDays(Number(e.target.value))}
              style={{ ...selectStyle, height: 36 }}
            />
            <span className="muted" style={{ fontSize: 12 }}>
              1 = daily. Hosts climb stages during the day; when it ends they are paid once
              for the highest stage they reached and tomorrow starts at Stage 1.
            </span>
          </label>
          <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Stage rewards paid in</span>
            <select style={selectStyle} value={currency} onChange={(e) => setCurrency(e.target.value)}>
              {PAY_IN.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
            <span className="muted" style={{ fontSize: 12 }}>
              Coins, diamonds or beans credit every stage grant in that wallet. Each stage
              uses the Paid-in field on the stage editor.
            </span>
          </label>
        </div>
      )}
      <div className="form-actions" style={{ marginTop: 12 }}>
        <Button loading={saving} disabled={loading} onClick={() => void save()}>
          Save policy
        </Button>
      </div>
    </Card>
    </div>
  )
}

/**
 * Grant a reward by hand. client_id acts as the idempotency key so a
 * double-click (or a retry on a flaky connection) grants exactly once.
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
  const [delivery, setDelivery] = useState<'claim' | 'direct'>('direct')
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
    const r = await post<Reward>('/v1/admin/pk-rank/grants', {
      client_id: `pkgrant-${userID}-${Date.now()}`,
      user_id: userID,
      amount: value,
      currency,
      delivery,
      title: 'PK ranking reward',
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
        hint="Paid through the same ledger and history as a stage reward."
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
          <option value="direct">Credit now</option>
          <option value="claim">Host claims in the app</option>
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
