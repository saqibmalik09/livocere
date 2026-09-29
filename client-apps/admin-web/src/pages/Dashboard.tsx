import { useEffect, useState } from 'react'
import { get } from '../lib/api'
import { Card } from '../ui/Field'
import { useAuth } from '../lib/auth'

export function DashboardPage() {
  const { session, appName } = useAuth()
  const [users, setUsers] = useState<number | null>(null)

  useEffect(() => {
    let cancelled = false
    void (async () => {
      const r = await get<{ items: unknown[]; total?: number }>('/v1/admin/users?limit=1')
      if (cancelled) return
      if (r.ok && typeof r.data.total === 'number') setUsers(r.data.total)
    })()
    return () => {
      cancelled = true
    }
  }, [])

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
      <div>
        <h1 style={{ margin: 0, fontSize: 22, fontWeight: 800, letterSpacing: -0.3 }}>Overview</h1>
        <p style={{ margin: '6px 0 0', color: 'var(--muted)', fontSize: 14 }}>
          Welcome back, {session?.user.full_name || session?.user.username}.
        </p>
      </div>
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))',
          gap: 12,
        }}
      >
        <Stat label="Console" value={appName} />
        <Stat label="Administrator" value={users === null ? '…' : `${users.toLocaleString()} users`} />
      </div>
      <Card title="Next">
        <p style={{ margin: 0, color: 'var(--muted)', fontSize: 14, lineHeight: 1.55 }}>
          Use Roles to define titles, uplines, referral targets, and which console pages each role can open. Settings
          controls referral code length. Your sidebar only shows what your role is allowed to see.
        </p>
      </Card>
    </div>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div
      style={{
        background: 'var(--surface)',
        border: '1px solid var(--line)',
        borderRadius: 'var(--radius)',
        padding: '12px 14px',
        boxShadow: 'var(--shadow)',
      }}
    >
      <div
        style={{
          fontSize: 11,
          fontWeight: 600,
          color: 'var(--muted)',
          textTransform: 'uppercase',
          letterSpacing: 0.04,
        }}
      >
        {label}
      </div>
      <div
        style={{
          marginTop: 6,
          fontSize: 16,
          fontWeight: 700,
          color: 'var(--ink)',
          overflowWrap: 'anywhere',
          lineHeight: 1.3,
        }}
      >
        {value}
      </div>
    </div>
  )
}
