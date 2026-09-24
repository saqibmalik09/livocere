import { useState } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'

const nav = [
  { to: '/', label: 'Overview', end: true },
  { to: '/profile', label: 'Profile', end: false },
  { to: '#', label: 'Users', soon: true },
  { to: '#', label: 'Roles', soon: true },
]

export function Shell() {
  const { session, appName, logout, mediaBase } = useAuth()
  const [open, setOpen] = useState(false)
  const user = session?.user
  const face = mediaUrl(mediaBase, user?.avatar_url || '')

  return (
    <div style={{ minHeight: '100%', display: 'flex', background: 'var(--wash)' }}>
      <aside
        data-open={open ? '1' : '0'}
        style={{
          width: 240,
          flexShrink: 0,
          background: 'var(--surface)',
          borderRight: '1px solid var(--line)',
          padding: '20px 14px',
          display: 'flex',
          flexDirection: 'column',
          gap: 6,
          top: 0,
          height: '100vh',
          zIndex: 40,
        }}
        className="admin-sidebar"
      >
        <div style={{ padding: '4px 10px 16px', fontWeight: 800, fontSize: 18, letterSpacing: -0.3 }}>
          {appName}
          <div style={{ fontSize: 11, fontWeight: 600, color: 'var(--muted)', marginTop: 2 }}>Console</div>
        </div>
        {nav.map((item) =>
          item.soon ? (
            <div
              key={item.label}
              style={{
                padding: '10px 12px',
                borderRadius: 'var(--radius-sm)',
                color: 'var(--muted)',
                fontSize: 14,
                fontWeight: 600,
                display: 'flex',
                justifyContent: 'space-between',
                opacity: 0.7,
              }}
            >
              {item.label}
              <span style={{ fontSize: 10, fontWeight: 700, textTransform: 'uppercase' }}>Soon</span>
            </div>
          ) : (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              onClick={() => setOpen(false)}
              style={({ isActive }) => ({
                padding: '10px 12px',
                borderRadius: 'var(--radius-sm)',
                fontSize: 14,
                fontWeight: 600,
                color: isActive ? 'var(--accent-hover)' : 'var(--ink-soft)',
                background: isActive ? 'var(--accent-soft)' : 'transparent',
              })}
            >
              {item.label}
            </NavLink>
          ),
        )}
        <div style={{ flex: 1 }} />
        <Button variant="ghost" size="sm" onClick={() => logout()} style={{ justifyContent: 'flex-start' }}>
          Sign out
        </Button>
      </aside>

      <div style={{ flex: 1, minWidth: 0, display: 'flex', flexDirection: 'column' }}>
        <header
          style={{
            height: 56,
            display: 'flex',
            alignItems: 'center',
            gap: 12,
            padding: '0 20px',
            borderBottom: '1px solid var(--line)',
            background: 'var(--surface)',
            position: 'sticky',
            top: 0,
            zIndex: 20,
          }}
        >
          <button
            type="button"
            aria-label="Menu"
            className="admin-menu"
            onClick={() => setOpen((v) => !v)}
            style={{
              width: 40,
              height: 40,
              borderRadius: 8,
              border: '1px solid var(--line)',
              background: 'var(--surface)',
              cursor: 'pointer',
            }}
          >
            ☰
          </button>
          <div style={{ flex: 1 }} />
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <div style={{ textAlign: 'right', lineHeight: 1.2 }}>
              <div style={{ fontSize: 13, fontWeight: 700 }}>{user?.full_name || user?.username}</div>
              <div style={{ fontSize: 12, color: 'var(--muted)' }}>@{user?.username}</div>
            </div>
            <div
              style={{
                width: 36,
                height: 36,
                borderRadius: '50%',
                background: 'var(--wash-deep)',
                overflow: 'hidden',
                display: 'grid',
                placeItems: 'center',
                fontWeight: 700,
                fontSize: 13,
              }}
            >
              {face ? (
                <img src={face} alt="" width={36} height={36} style={{ objectFit: 'cover' }} loading="lazy" />
              ) : (
                (user?.full_name || user?.username || '?').slice(0, 1).toUpperCase()
              )}
            </div>
          </div>
        </header>
        <main style={{ padding: '22px 20px 40px', maxWidth: 1080, width: '100%', margin: '0 auto' }}>
          <Outlet />
        </main>
      </div>

      {open ? (
        <div
          onClick={() => setOpen(false)}
          style={{ position: 'fixed', inset: 0, background: 'rgba(15,23,42,0.35)', zIndex: 30 }}
        />
      ) : null}

      <style>{`
        .admin-sidebar { position: sticky; }
        .admin-menu { display: none; align-items: center; justify-content: center; }
        @media (max-width: 800px) {
          .admin-sidebar {
            position: fixed;
            left: 0;
            transform: translateX(-105%);
            transition: transform 160ms ease;
          }
          .admin-sidebar[data-open="1"] { transform: translateX(0); }
          .admin-menu { display: inline-flex !important; }
        }
      `}</style>
    </div>
  )
}
