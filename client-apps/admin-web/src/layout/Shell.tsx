import { useEffect, useState } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'

type NavItem = {
  to: string
  label: string
  end?: boolean
  perm?: string
}

const NAV: NavItem[] = [
  { to: '/', label: 'Overview', end: true },
  { to: '/roles', label: 'Roles', perm: 'admin.manage_roles' },
  { to: '/permissions', label: 'Permissions', perm: 'admin.manage_permissions' },
  { to: '/network', label: 'My network', perm: 'admin.view_network' },
  { to: '/settings', label: 'Settings', perm: 'admin.manage_settings' },
  { to: '/profile', label: 'Profile' },
]

export function Shell() {
  const { session, appName, logout, mediaBase, can } = useAuth()
  const [open, setOpen] = useState(false)
  const user = session?.user
  const face = mediaUrl(mediaBase, user?.avatar_url || '')

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('keydown', onKey)
    const prev = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      document.removeEventListener('keydown', onKey)
      document.body.style.overflow = prev
    }
  }, [open])

  const items = NAV.filter((item) => !item.perm || can(item.perm))

  return (
    <div className="admin-shell">
      {open ? <div className="admin-backdrop" onClick={() => setOpen(false)} aria-hidden /> : null}

      <aside className="admin-sidebar" data-open={open ? '1' : '0'} aria-label="Main navigation">
        <div className="admin-sidebar-top">
          <div>
            <div className="admin-brand">{appName}</div>
            <div className="admin-brand-sub">Console</div>
          </div>
          <button type="button" className="admin-icon-btn admin-close" aria-label="Close menu" onClick={() => setOpen(false)}>
            ✕
          </button>
        </div>
        <nav className="admin-nav">
          {items.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              onClick={() => setOpen(false)}
              className={({ isActive }) => (isActive ? 'admin-nav-link is-active' : 'admin-nav-link')}
            >
              {item.label}
            </NavLink>
          ))}
        </nav>
        <div className="admin-sidebar-foot">
          <Button variant="ghost" size="sm" onClick={() => logout()} style={{ justifyContent: 'flex-start', width: '100%' }}>
            Sign out
          </Button>
        </div>
      </aside>

      <div className="admin-main">
        <header className="admin-topbar">
          <button
            type="button"
            className="admin-icon-btn admin-menu"
            aria-label={open ? 'Close menu' : 'Open menu'}
            aria-expanded={open}
            onClick={() => setOpen((v) => !v)}
          >
            <span className="admin-burger" data-open={open ? '1' : '0'} />
          </button>
          <div style={{ flex: 1 }} />
          <div className="admin-userchip">
            <div className="admin-userchip-text">
              <div className="admin-userchip-name">{user?.full_name || user?.username}</div>
              <div className="admin-userchip-handle">@{user?.username}</div>
            </div>
            <div className="admin-avatar">
              {face ? (
                <img src={face} alt="" width={36} height={36} style={{ objectFit: 'cover' }} loading="lazy" />
              ) : (
                (user?.full_name || user?.username || '?').slice(0, 1).toUpperCase()
              )}
            </div>
          </div>
        </header>
        <main className="admin-content">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
