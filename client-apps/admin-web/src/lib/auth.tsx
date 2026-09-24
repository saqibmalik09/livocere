import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import {
  api,
  appName,
  clearTokens,
  deviceKey,
  getAccess,
  getRefresh,
  post,
  setTokens,
} from './api'

export type User = {
  id: string
  username: string
  full_name: string
  email: string
  avatar_url: string
  bio: string
  location: string
  password_login_active: boolean
}

export type Session = {
  user: User
  roles: string[]
  permissions: string[]
}

type AuthState = {
  ready: boolean
  session: Session | null
  appName: string
  mediaBase: string
  login: (identifier: string, password: string) => Promise<{ ok: true } | { ok: false; message: string }>
  logout: () => Promise<void>
  refreshMe: () => Promise<void>
  refreshConfig: () => Promise<void>
  setUser: (user: User) => void
  can: (slug: string) => boolean
}

const AuthCtx = createContext<AuthState | null>(null)

const DASHBOARD_PERM = 'admin.view_dashboard'

export function AuthProvider({ children }: { children: ReactNode }) {
  const [ready, setReady] = useState(false)
  const [session, setSession] = useState<Session | null>(null)
  const [name, setName] = useState(appName())
  const [mediaBase, setMediaBase] = useState('')

  const applySession = useCallback((raw: {
    user: User
    roles?: string[]
    permissions?: string[]
    tokens?: { access_token: string; refresh_token: string }
  }) => {
    if (raw.tokens) setTokens(raw.tokens.access_token, raw.tokens.refresh_token)
    setSession({
      user: raw.user,
      roles: raw.roles || [],
      permissions: raw.permissions || [],
    })
  }, [])

  const refreshMe = useCallback(async () => {
    const r = await api<{
      user: User
      roles: string[]
      permissions: string[]
    }>('GET', '/v1/auth/me', { auth: true })
    if (!r.ok) {
      clearTokens()
      setSession(null)
      return
    }
    setSession({
      user: r.data.user,
      roles: r.data.roles || [],
      permissions: r.data.permissions || [],
    })
  }, [])

  const refreshConfig = useCallback(async () => {
    const cfg = await api<{
      app_name?: string
      media_base_url?: string
      favicon_key?: string
    }>('GET', '/v1/config', { auth: false })
    if (!cfg.ok) return
    if (cfg.data.app_name) setName(cfg.data.app_name)
    if (cfg.data.media_base_url) setMediaBase(cfg.data.media_base_url.replace(/\/$/, ''))
    const fav = cfg.data.favicon_key
    if (fav && cfg.data.media_base_url) {
      const href = mediaUrl(cfg.data.media_base_url.replace(/\/$/, ''), fav)
      let link = document.querySelector<HTMLLinkElement>("link[rel='icon']")
      if (!link) {
        link = document.createElement('link')
        link.rel = 'icon'
        document.head.appendChild(link)
      }
      link.href = href
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    ;(async () => {
      await refreshConfig()
      if (getAccess() || getRefresh()) {
        await refreshMe()
      }
      if (!cancelled) setReady(true)
    })()
    return () => {
      cancelled = true
    }
  }, [refreshMe, refreshConfig])

  const login = useCallback(
    async (identifier: string, password: string) => {
      const r = await post<{
        user: User
        roles: string[]
        permissions: string[]
        tokens: { access_token: string; refresh_token: string }
      }>(
        '/v1/auth/login',
        {
          identifier: identifier.trim(),
          password,
          device: { key: deviceKey(), platform: 'web', model: navigator.userAgent.slice(0, 80) },
        },
        { auth: false },
      )
      if (!r.ok) return { ok: false as const, message: r.message }
      applySession(r.data)
      return { ok: true as const }
    },
    [applySession],
  )

  const logout = useCallback(async () => {
    await post('/v1/auth/logout', {}, { auth: true }).catch(() => undefined)
    clearTokens()
    setSession(null)
  }, [])

  const can = useCallback(
    (slug: string) => !!session?.permissions?.includes(slug),
    [session],
  )

  const value = useMemo<AuthState>(
    () => ({
      ready,
      session,
      appName: name,
      mediaBase,
      login,
      logout,
      refreshMe,
      refreshConfig,
      setUser: (user) => setSession((s) => (s ? { ...s, user } : s)),
      can,
    }),
    [ready, session, name, mediaBase, login, logout, refreshMe, refreshConfig, can],
  )

  return <AuthCtx.Provider value={value}>{children}</AuthCtx.Provider>
}

export function useAuth(): AuthState {
  const v = useContext(AuthCtx)
  if (!v) throw new Error('useAuth outside AuthProvider')
  return v
}

export function mediaUrl(base: string, key: string): string {
  if (!key) return ''
  if (key.startsWith('http')) return key
  if (!base) return key
  return `${base}/${key.replace(/^\//, '')}`
}

export { DASHBOARD_PERM }
