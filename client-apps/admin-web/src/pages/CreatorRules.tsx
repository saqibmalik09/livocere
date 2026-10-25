import { useCallback, useEffect, useState, type CSSProperties } from 'react'
import { del, get, post, put } from '../lib/api'
import { rolesApi, type RoleView } from '../lib/roles'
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
  amount: number
  currency: string
  delivery: string // direct | claim
  min_followers: number
  min_gift_value: number
  role_ids: string
  sort: number
}

const METRICS = ['views', 'likes', 'comments', 'shares', 'gift_value', 'followers']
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

/**
 * Milestone rules: "reach X views / likes / comments / shares / gift value /
 * followers → Y". Each rule awards once per qualifying post (or once per
 * account) and can pay a fixed amount or a percentage of gift earnings,
 * instantly or into the claim queue. Rules apply within ~1 minute of saving.
 */
export function CreatorRulesPage() {
  const [rules, setRules] = useState<CreatorRule[]>([])
  const [draft, setDraft] = useState<CreatorRule | null>(null)
  const [roles, setRoles] = useState<RoleView[]>([])
  const [loading, setLoading] = useState(true)
  const [busyID, setBusyID] = useState('')
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    const [r, rr] = await Promise.all([get<{ rules: CreatorRule[] }>('/v1/admin/creator/rules'), rolesApi.list()])
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setRules(r.data.rules || [])
    if (rr.ok) setRoles((rr.data.items || []).filter((x) => x.status === 2))
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const saveRule = async (rule: CreatorRule) => {
    setBusyID(rule.id || 'new')
    setError('')
    setOk('')
    const r = rule.id
      ? await put<{ rule: CreatorRule }>(`/v1/admin/creator/rules/${rule.id}`, rule)
      : await post<{ rule: CreatorRule }>('/v1/admin/creator/rules', rule)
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
            Bonuses creators earn by reaching numbers: views, likes, comments, shares, gift earnings or followers.
            Per-post rules award once per qualifying post; account rules once per creator. Percent rewards are basis
            points of gift earnings (100 = 1%).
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
            roles={roles}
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
            No milestone rules yet — creators only earn direct gift credits until one exists.
          </p>
        </Card>
      ) : (
        rules.map((rule) => (
          <Card key={rule.id}>
            <RuleEditor
              rule={rule}
              roles={roles}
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
    </div>
  )
}

function RuleEditor({
  rule,
  roles,
  busy,
  onChange,
  onSave,
  onCancel,
  onDelete,
}: {
  rule: CreatorRule
  roles: RoleView[]
  busy: boolean
  onChange: (patch: Partial<CreatorRule>) => void
  onSave: () => void
  onCancel?: () => void
  onDelete?: () => void
}) {
  const picked = new Set(
    (rule.role_ids || '')
      .split(',')
      .map((s) => Number(s.trim()))
      .filter((n) => n > 0),
  )
  const toggleRole = (id: number) => {
    const next = new Set(picked)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    onChange({ role_ids: [...next].sort((a, b) => a - b).join(',') })
  }
  const sel = (label: string, value: string | number, options: { v: string | number; t: string }[], set: (v: string) => void) => (
    <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
      <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>{label}</span>
      <select style={selectStyle} value={String(value)} onChange={(e) => set(e.target.value)}>
        {options.map((o) => (
          <option key={String(o.v)} value={String(o.v)}>
            {o.t}
          </option>
        ))}
      </select>
    </label>
  )
  return (
    <div>
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'flex-end' }}>
        <Field label="Name" value={rule.name} maxLength={80} onChange={(e) => onChange({ name: e.target.value })} />
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Enabled</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', minHeight: 36 }}>
            <input type="checkbox" checked={rule.enabled} onChange={(e) => onChange({ enabled: e.target.checked })} />
            <span style={{ fontSize: 13 }}>{rule.enabled ? 'On' : 'Off'}</span>
          </label>
        </label>
        {sel('Applies to', rule.scope, [
          { v: 1, t: 'Each post' },
          { v: 2, t: 'Whole account' },
        ], (v) => onChange({ scope: Number(v), ...(v === '2' ? {} : rule.metric === 'followers' ? { metric: 'views' } : {}) }))}
        {rule.scope === 1
          ? sel('Post kind', rule.post_kind, [
              { v: 0, t: 'Any post' },
              { v: 1, t: 'Videos only' },
              { v: 2, t: 'Photos only' },
            ], (v) => onChange({ post_kind: Number(v) }))
          : null}
        {sel(
          'Metric',
          rule.metric,
          METRICS.filter((m) => m !== 'followers' || rule.scope === 2).map((m) => ({ v: m, t: m.replace('_', ' ') })),
          (v) => onChange({ metric: v }),
        )}
        <Field
          label="Threshold"
          type="number"
          min={1}
          value={String(rule.threshold)}
          onChange={(e) => onChange({ threshold: Math.floor(Number(e.target.value) || 0) })}
        />
        {sel('Reward', rule.reward_kind, [
          { v: 'fixed', t: 'Fixed amount' },
          { v: 'percent_of_gifts', t: '% of gift earnings' },
        ], (v) => onChange({ reward_kind: v }))}
        <Field
          label={rule.reward_kind === 'percent_of_gifts' ? 'Amount (bps)' : 'Amount'}
          type="number"
          min={1}
          max={rule.reward_kind === 'percent_of_gifts' ? 10000 : undefined}
          value={String(rule.amount)}
          onChange={(e) => onChange({ amount: Math.floor(Number(e.target.value) || 0) })}
        />
        {sel('Currency', rule.currency, CURRENCIES.map((c) => ({ v: c, t: c })), (v) => onChange({ currency: v }))}
        {sel('Delivery', rule.delivery, [
          { v: 'direct', t: 'Instant' },
          { v: 'claim', t: 'Claim' },
        ], (v) => onChange({ delivery: v }))}
        <Field
          label="Min followers"
          type="number"
          min={0}
          value={String(rule.min_followers)}
          onChange={(e) => onChange({ min_followers: Math.floor(Number(e.target.value) || 0) })}
        />
        <Field
          label="Min gift earnings"
          type="number"
          min={0}
          value={String(rule.min_gift_value)}
          onChange={(e) => onChange({ min_gift_value: Math.floor(Number(e.target.value) || 0) })}
        />
      </div>
      <div style={{ marginTop: 10 }}>
        <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Creator roles (empty = everyone)</span>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, marginTop: 6 }}>
          {roles.map((r) => (
            <button
              key={r.id}
              type="button"
              style={{
                cursor: 'pointer',
                border: picked.has(r.id) ? '1px solid var(--brand, #4f46e5)' : '1px solid var(--line)',
                background: picked.has(r.id) ? 'var(--brand-soft, #eef2ff)' : 'var(--surface)',
                borderRadius: 999,
                padding: '4px 12px',
                fontSize: 13,
              }}
              onClick={() => toggleRole(r.id)}
            >
              {r.title || r.name} <span className="muted">#{r.id}</span>
            </button>
          ))}
        </div>
      </div>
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
