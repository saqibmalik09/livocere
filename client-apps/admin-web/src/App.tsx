import { lazy, Suspense } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { AuthProvider, DASHBOARD_PERM, useAuth } from './lib/auth'
import { Shell } from './layout/Shell'
import { PageLoader } from './ui/Loader'

const LoginPage = lazy(() => import('./pages/Login').then((m) => ({ default: m.LoginPage })))
const ForbiddenPage = lazy(() => import('./pages/Forbidden').then((m) => ({ default: m.ForbiddenPage })))
const DashboardPage = lazy(() => import('./pages/Dashboard').then((m) => ({ default: m.DashboardPage })))
const ProfilePage = lazy(() => import('./pages/Profile').then((m) => ({ default: m.ProfilePage })))

function RequireAuth({ children }: { children: React.ReactNode }) {
  const { ready, session, can } = useAuth()
  if (!ready) return <PageLoader label="Loading session…" />
  if (!session) return <Navigate to="/login" replace />
  if (!can(DASHBOARD_PERM)) return <Navigate to="/forbidden" replace />
  return children
}

function AppRoutes() {
  return (
    <Suspense fallback={<PageLoader />}>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/forbidden" element={<ForbiddenPage />} />
        <Route
          path="/"
          element={
            <RequireAuth>
              <Shell />
            </RequireAuth>
          }
        >
          <Route index element={<DashboardPage />} />
          <Route path="profile" element={<ProfilePage />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </Suspense>
  )
}

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <AppRoutes />
      </BrowserRouter>
    </AuthProvider>
  )
}
