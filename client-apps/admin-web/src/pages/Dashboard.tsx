import { Card } from '../ui/Field'
import { useAuth } from '../lib/auth'

export function DashboardPage() {
  const { session, appName } = useAuth()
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
          gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))',
          gap: 14,
        }}
      >
        <Stat label="Console" value={appName} />
        <Stat label="Your roles" value={(session?.roles || []).join(', ') || '—'} />
        <Stat label="Permissions" value={String(session?.permissions?.length ?? 0)} />
      </div>
      <Card title="Next">
        <p style={{ margin: 0, color: 'var(--muted)', fontSize: 14, lineHeight: 1.55 }}>
          Use Roles to define titles, uplines, referral targets, and which console pages each role can open. Permissions
          lets you add new abilities; Settings controls referral code length. Your sidebar only shows what your role is
          allowed to see.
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
        padding: '16px 18px',
        boxShadow: 'var(--shadow)',
      }}
    >
      <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--muted)', textTransform: 'uppercase', letterSpacing: 0.04 }}>
        {label}
      </div>
      <div style={{ marginTop: 8, fontSize: 18, fontWeight: 700, color: 'var(--ink)', wordBreak: 'break-word' }}>
        {value}
      </div>
    </div>
  )
}
