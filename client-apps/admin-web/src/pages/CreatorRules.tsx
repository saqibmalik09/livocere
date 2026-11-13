import { useCallback, useEffect, useState, type CSSProperties } from 'react'
import { del, get, post, put } from '../lib/api'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

export type CreatorRule = {
  id: string
  name: string
  enabled: boolean
  post_kind: number // 0 any · 1 video · 2 photo
  scope: number // 1 per post · 2 account
  metric: string
  threshold: number
  reward_kind: string // fixed | percent_of_gifts
  amount: number // fixed amount, or basis points when percent
  currency: string
  delivery: string // direct | claim
  min_followers: number
  min_gift_value: number
  role_ids: string
  sort: number
}

const METRIC_LABELS: Record<string, string> = {
  views: 'Views',
  likes: 'Likes',
  comments: 'Comments',
  shares: 'Shares',
  gift_value: 'Gift earnings',
  followers: 'Followers',
}
const CURRENCIES = ['coins', 'diamonds', 'beans']

const selectStyle: CSSProperties = {
  height: 36,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 10px',
  background: 'var(--surface)',
  fontSize: 13,
}

const emptyRule = (): CreatorRule => ({
  id: '',
  name: '',
  enabled: true,
  post_kind: 0,
  scope: 1,
  metric: 'views',
  threshold: 1000,
  reward_kind: 'fixed',
  amount: 100,
  currency: 'coins',
  delivery: 'direct',
  min_followers: 0,
  min_gift_value: 0,
  role_ids: '',
  sort: 0,
})

/** The plain sentence a creator reads for one rule — same wording the app shows. */
function ruleLine(r: CreatorRule): string {
  const metric = (METRIC_LABELS[r.metric] || r.metric).toLowerCase()
  const where =
    r.scope === 1 ? (r.post_kind === 1 ? ' on a video' : r.post_kind === 2 ? ' on a photo post' : ' on a post') : ''
  const reward =
    r.reward_kind === 'percent_of_gifts'
      ? `${(r.amount / 100).toLocaleString(undefined, { maximumFractionDigits: 2 })}% of its gift earnings`
      : `${r.amount.toLocaleString()} ${r.currency}`
  let line = `Reach ${r.threshold.toLocaleString()} ${metric}${where} and earn ${reward}.`
  if (r.delivery === 'claim') line += ' Claim it from your rewards.'
  return line
}

type CreatorSettings = {
  values?: Record<string, boolean | number | string>
}

/**
 * Milestone rules: each rule is one goal — "when <metric> reaches <target>,
 * give <reward>". Add as many rules as you like: every metric (views, likes,
 * comments, shares, gift earnings, followers) can have its own rules, each
 * with its own fixed amount or percentage. Rules apply within ~1 minute of
 * saving. Which creators can earn is set in Settings → Creator rewards.
 */
export function CreatorRulesPage() {
  const [rules, setRules] = useState<CreatorRule[]>([])
  const [draft, setDraft] = useState<CreatorRule | null>(null)
  const [settings, setSettings] = useState<Record<string, boolean | number | string>>({})
  const [loading, setLoading] = useState(true)
  const [busyID, setBusyID] = useState('')
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    const [r, s] = await Promise.all([
      get<{ rules: CreatorRule[] }>('/v1/admin/creator/rules'),
      // Best effort: the policy preview also uses Settings values. A viewer
      // without the settings permission still gets the rules list.
      get<CreatorSettings>('/v1/admin/settings/creator'),
    ])
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setRules(r.data.rules || [])
    if (s.ok) setSettings(s.data.values || {})
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const saveRule = async (rule: CreatorRule) => {
    setBusyID(rule.id || 'new')
    setError('')
    setOk('')
    // The id travels in the URL, never the body (the server assigns ids).
    const { id: _id, ...body } = rule
    const r = rule.id
      ? await put<{ rule: CreatorRule }>(`/v1/admin/creator/rules/${rule.id}`, body)
      : await post<{ rule: CreatorRule }>('/v1/admin/creator/rules', body)
    setBusyID('')
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(rule.id ? 'Rule updated.' : 'Rule created.')
    setDraft(null)
    void load()
  }

  const removeRule = async (rule: CreatorRule) => {
    if (!window.confirm(`Delete the rule "${rule.name}"? Already-granted bonuses are kept.`)) return
    setBusyID(rule.id)
    setError('')
    setOk('')
    const r = await del(`/v1/admin/creator/rules/${rule.id}`)
    setBusyID('')
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk('Rule deleted.')
    void load()
  }

  if (loading) {
    return (
      <div className="withdraw-page">
        <PageLoader label="Loading milestone rules…" />
      </div>
    )
  }

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Milestone rules</h1>
          <p>
            Each rule is one goal: when a number (views, likes, comments, shares, gift earnings or followers) reaches
            a target, the creator gets a reward — a fixed amount or a percentage of gift earnings. Add as many rules
            as you need; every metric can have its own rules with different targets and rewards. Which creators can
            earn is set in Settings → Creator rewards.
          </p>
        </div>
        <Button onClick={() => setDraft(emptyRule())} disabled={draft != null}>
          + New rule
        </Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      {draft ? (
        <Card>
          <h2 style={{ margin: '0 0 12px', fontSize: 15 }}>New rule</h2>
          <RuleEditor
            rule={draft}
            busy={busyID === 'new'}
            onChange={(patch) => setDraft((old) => (old ? { ...old, ...patch } : old))}
            onSave={() => void saveRule(draft)}
            onCancel={() => setDraft(null)}
          />
        </Card>
      ) : null}

      {rules.length === 0 && !draft ? (
        <Card>
          <p className="muted" style={{ margin: 0 }}>
            No milestone rules yet — creators only earn gift credits until one exists.
          </p>
        </Card>
      ) : (
        rules.map((rule) => (
          <Card key={rule.id}>
            <RuleEditor
              rule={rule}
              busy={busyID === rule.id}
              onChange={(patch) => setRules((old) => old.map((x) => (x.id === rule.id ? { ...x, ...patch } : x)))}
              onSave={() => {
                const current = rules.find((x) => x.id === rule.id)
                if (current) void saveRule(current)
              }}
              onDelete={() => void removeRule(rule)}
            />
          </Card>
        ))
      )}

      <PolicyPreview rules={rules} settings={settings} />
    </div>
  )
}

function RuleEditor({
  rule,
  busy,
  onChange,
  onSave,
  onCancel,
  onDelete,
}: {
  rule: CreatorRule
  busy: boolean
  onChange: (patch: Partial<CreatorRule>) => void
  onSave: () => void
  onCancel?: () => void
  onDelete?: () => void
}) {
  const isPercent = rule.reward_kind === 'percent_of_gifts'
  const sel = (
    label: string,
    value: string | number,
    options: { v: string | number; t: string }[],
    set: (v: string) => void,
    help?: string,
  ) => (
    <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
      <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>{label}</span>
      <select style={selectStyle} value={String(value)} onChange={(e) => set(e.target.value)}>
        {options.map((o) => (
          <option key={String(o.v)} value={String(o.v)}>
            {o.t}
          </option>
        ))}
      </select>
      {help ? (
        <span className="muted" style={{ fontSize: 12 }}>
          {help}
        </span>
      ) : null}
    </label>
  )
  const metricLabel = (METRIC_LABELS[rule.metric] || rule.metric).toLowerCase()
  return (
    <div>
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'flex-start' }}>
        <Field label="Rule name" value={rule.name} maxLength={80} onChange={(e) => onChange({ name: e.target.value })} />
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Enabled</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input type="checkbox" checked={rule.enabled} onChange={(e) => onChange({ enabled: e.target.checked })} />
            <span style={{ fontSize: 13 }}>{rule.enabled ? 'On' : 'Off'}</span>
          </label>
        </label>
      </div>

      <h3 style={{ margin: '14px 0 8px', fontSize: 13, color: 'var(--ink-soft)' }}>Goal — when does it pay?</h3>
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'flex-start' }}>
        {sel(
          'Counted on',
          rule.scope,
          [
            { v: 1, t: 'Every post separately' },
            { v: 2, t: 'The whole account' },
          ],
          (v) => onChange({ scope: Number(v), ...(v === '1' && rule.metric === 'followers' ? { metric: 'views' } : {}) }),
          rule.scope === 1 ? 'Each post that reaches the goal earns the reward once.' : 'The account earns the reward once, ever.',
        )}
        {rule.scope === 1
          ? sel(
              'Post type',
              rule.post_kind,
              [
                { v: 0, t: 'Any post' },
                { v: 1, t: 'Videos only' },
                { v: 2, t: 'Photos only' },
              ],
              (v) => onChange({ post_kind: Number(v) }),
            )
          : null}
        {sel(
          'What is counted',
          rule.metric,
          Object.entries(METRIC_LABELS)
            .filter(([m]) => m !== 'followers' || rule.scope === 2)
            .map(([v, t]) => ({ v, t })),
          (v) => onChange({ metric: v }),
          'One rule per goal — add more rules for other metrics or targets.',
        )}
        <Field
          label={`Goal number (${metricLabel})`}
          hint={`Pays when ${metricLabel} reach this number. Example: 10000.`}
          type="number"
          min={1}
          value={String(rule.threshold)}
          onChange={(e) => onChange({ threshold: Math.floor(Number(e.target.value) || 0) })}
        />
      </div>

      <h3 style={{ margin: '14px 0 8px', fontSize: 13, color: 'var(--ink-soft)' }}>Reward — what does it pay?</h3>
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'flex-start' }}>
        {sel(
          'Reward type',
          rule.reward_kind,
          [
            { v: 'fixed', t: 'Fixed amount' },
            { v: 'percent_of_gifts', t: 'Percentage of gift earnings' },
          ],
          (v) => onChange({ reward_kind: v, amount: v === 'percent_of_gifts' ? 500 : 100 }),
        )}
        {isPercent ? (
          <Field
            label="Percentage (%)"
            hint="Of the gift earnings counted by this rule. Example: 5 = 5%."
            type="number"
            min={0.01}
            max={100}
            step={0.5}
            value={String(rule.amount / 100)}
            onChange={(e) => onChange({ amount: Math.max(1, Math.round((Number(e.target.value) || 0) * 100)) })}
          />
        ) : (
          <Field
            label="Amount"
            hint="A fixed sum, paid once when the goal is reached."
            type="number"
            min={1}
            value={String(rule.amount)}
            onChange={(e) => onChange({ amount: Math.floor(Number(e.target.value) || 0) })}
          />
        )}
        {sel('Paid in', rule.currency, CURRENCIES.map((c) => ({ v: c, t: c })), (v) => onChange({ currency: v }))}
        {sel(
          'Delivery',
          rule.delivery,
          [
            { v: 'direct', t: 'Instant — added to balance' },
            { v: 'claim', t: 'Claim — creator collects it' },
          ],
          (v) => onChange({ delivery: v }),
        )}
      </div>

      <h3 style={{ margin: '14px 0 8px', fontSize: 13, color: 'var(--ink-soft)' }}>Extra conditions (optional)</h3>
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'flex-start' }}>
        <Field
          label="Minimum followers"
          hint="0 = no follower requirement."
          type="number"
          min={0}
          value={String(rule.min_followers)}
          onChange={(e) => onChange({ min_followers: Math.floor(Number(e.target.value) || 0) })}
        />
        <Field
          label="Minimum gift earnings"
          hint="The post (or account) must also have earned this much from gifts. 0 = none."
          type="number"
          min={0}
          value={String(rule.min_gift_value)}
          onChange={(e) => onChange({ min_gift_value: Math.floor(Number(e.target.value) || 0) })}
        />
      </div>

      <p className="muted" style={{ margin: '12px 0 0', fontSize: 13, fontStyle: 'italic' }}>
        Creators will read: “{ruleLine(rule)}”
      </p>

      <div style={{ display: 'flex', gap: 8, marginTop: 12 }}>
        <Button size="sm" loading={busy} onClick={onSave}>
          {rule.id ? 'Save rule' : 'Create rule'}
        </Button>
        {onCancel ? (
          <Button size="sm" variant="ghost" onClick={onCancel}>
            Cancel
          </Button>
        ) : null}
        {onDelete ? (
          <Button size="sm" variant="ghost" onClick={onDelete}>
            Delete
          </Button>
        ) : null}
      </div>
    </div>
  )
}

/**
 * The full policy exactly as creators see it on their rewards screen:
 * the intro and delivery line from Settings, then one line per enabled rule.
 */
function PolicyPreview({
  rules,
  settings,
}: {
  rules: CreatorRule[]
  settings: Record<string, boolean | number | string>
}) {
  const lines: string[] = []
  const intro = String(settings.policy_text ?? '').trim()
  if (intro) lines.push(intro)
  if (settings.gift_delivery !== undefined) {
    lines.push(
      settings.gift_delivery === 'claim'
        ? `Gift earnings are added to your rewards; claim them once you reach ${Number(settings.claim_min ?? 0).toLocaleString()}.`
        : 'Gift earnings are added to your balance instantly.',
    )
  }
  for (const r of rules) {
    if (r.enabled) lines.push(ruleLine(r))
  }
  return (
    <Card>
      <h2 style={{ margin: '0 0 8px', fontSize: 15 }}>What creators will see</h2>
      <p className="muted" style={{ margin: '0 0 12px', fontSize: 13 }}>
        Built from Settings → Creator rewards (intro and gift delivery) plus every enabled rule above.
        {settings.show_policy === false ? ' Policy display is OFF in Settings, so creators currently see none of it.' : ''}
      </p>
      {lines.length === 0 ? (
        <p className="muted" style={{ margin: 0 }}>Nothing yet — add a rule or a policy intro in Settings.</p>
      ) : (
        <ul style={{ margin: 0, paddingLeft: 18, display: 'flex', flexDirection: 'column', gap: 6, fontSize: 13 }}>
          {lines.map((l, i) => (
            <li key={i}>{l}</li>
          ))}
        </ul>
      )}
    </Card>
  )
}
