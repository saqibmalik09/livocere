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
  { to: '/users', label: 'Users', perm: 'admin.manage_users' },
  { to: '/accounts', label: 'Accounts', perm: 'admin.manage_users' },
  { to: '/live', label: 'Live', perm: 'admin.manage_live' },
  { to: '/gifts', label: 'Gifts', perm: 'finance.manage_gifts' },
  { to: '/stickers', label: 'Stickers', perm: 'finance.manage_stickers' },
  { to: '/banners', label: 'Banners', perm: 'finance.manage_banners' },
  { to: '/store', label: 'Store', perm: 'finance.manage_store' },
  { to: '/frame-purchases', label: 'Store purchases', perm: 'finance.manage_store' },
  { to: '/levels', label: 'Levels', perm: 'finance.manage_levels' },
  { to: '/level-users', label: 'Level users', perm: 'finance.manage_levels' },
  { to: '/withdrawals', label: 'Withdrawals', perm: 'finance.manage_withdrawals' },
  { to: '/payment-methods', label: 'Payment methods', perm: 'finance.manage_withdrawals' },
  { to: '/roles', label: 'Roles', perm: 'admin.manage_roles' },
  { to: '/role-applications', label: 'Role apps', perm: 'admin.assign_roles' },
  { to: '/permissions', label: 'Permissions', perm: 'admin.manage_permissions' },
  { to: '/network', label: 'My network', perm: 'admin.view_network' },
  { to: '/settings', label: 'Settings', perm: 'admin.manage_settings' },
  { to: '/profile', label: 'Profile' },
]

const COLLAPSE_KEY = 'xani.admin.sidebarCollapsed'

export function Shell() {
  const { session, appName, logout, mediaBase, can } = useAuth()
  const [open, setOpen] = useState(false)
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem(COLLAPSE_KEY) === '1')
  const user = session?.user
  const face = mediaUrl(mediaBase, user?.avatar_url || '')

  useEffect(() => {
    localStorage.setItem(COLLAPSE_KEY, collapsed ? '1' : '0')
  }, [collapsed])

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
  const toggleDesktop = () => setCollapsed((v) => !v)
  const toggleMobile = () => setOpen((v) => !v)

  return (
    <div className="admin-shell" data-collapsed={collapsed ? '1' : '0'}>
      {open ? <div className="admin-backdrop" onClick={() => setOpen(false)} aria-hidden /> : null}

      <aside className="admin-sidebar" data-open={open ? '1' : '0'} aria-label="Main navigation">
        <div className="admin-sidebar-top">
          <div className="admin-brand-block">
            <div className="admin-brand">{appName}</div>
            <div className="admin-brand-sub">Console</div>
          </div>
          <button
            type="button"
            className="admin-icon-btn admin-sidebar-toggle"
            aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
            title={collapsed ? 'Expand' : 'Collapse'}
            onClick={toggleDesktop}
          >
            <span className="admin-burger" data-open={collapsed ? '0' : '1'} />
          </button>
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
              title={item.label}
              onClick={() => setOpen(false)}
              className={({ isActive }) => (isActive ? 'admin-nav-link is-active' : 'admin-nav-link')}
            >
              <span className="admin-nav-label">{item.label}</span>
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
            onClick={toggleMobile}
          >
            <span className="admin-burger" data-open={open ? '1' : '0'} />
          </button>
          <button
            type="button"
            className="admin-icon-btn admin-desktop-menu"
            aria-label={collapsed ? 'Show sidebar' : 'Hide sidebar'}
            onClick={toggleDesktop}
          >
            <span className="admin-burger" data-open={collapsed ? '0' : '1'} />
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
