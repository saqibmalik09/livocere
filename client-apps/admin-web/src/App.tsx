import { lazy, Suspense } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { AuthProvider, DASHBOARD_PERM, canEnterConsole, useAuth } from './lib/auth'
import { Shell } from './layout/Shell'
import { PageLoader } from './ui/Loader'

const LoginPage = lazy(() => import('./pages/Login').then((m) => ({ default: m.LoginPage })))
const JoinApplyPage = lazy(() => import('./pages/JoinApply').then((m) => ({ default: m.JoinApplyPage })))
const PublicProfilePage = lazy(() => import('./pages/PublicProfile').then((m) => ({ default: m.PublicProfilePage })))
const PublicLivePage = lazy(() => import('./pages/PublicLive').then((m) => ({ default: m.PublicLivePage })))
const PrivacyPolicyPage = lazy(() => import('./pages/PrivacyPolicy').then((m) => ({ default: m.PrivacyPolicyPage })))
const ForbiddenPage = lazy(() => import('./pages/Forbidden').then((m) => ({ default: m.ForbiddenPage })))
const DashboardPage = lazy(() => import('./pages/Dashboard').then((m) => ({ default: m.DashboardPage })))
const ProfilePage = lazy(() => import('./pages/Profile').then((m) => ({ default: m.ProfilePage })))
const RolesPage = lazy(() => import('./pages/Roles').then((m) => ({ default: m.RolesPage })))
const ApprovalsPage = lazy(() => import('./pages/Approvals').then((m) => ({ default: m.ApprovalsPage })))
const MembersPage = lazy(() => import('./pages/Members').then((m) => ({ default: m.MembersPage })))
const FacesPage = lazy(() => import('./pages/Faces').then((m) => ({ default: m.FacesPage })))
const MemberDetailPage = lazy(() => import('./pages/Members').then((m) => ({ default: m.MemberDetailPage })))
const AuditPage = lazy(() => import('./pages/Audit').then((m) => ({ default: m.AuditPage })))
const PermissionsPage = lazy(() => import('./pages/Permissions').then((m) => ({ default: m.PermissionsPage })))
const SettingsPage = lazy(() => import('./pages/Settings').then((m) => ({ default: m.SettingsPage })))
const NotificationsPage = lazy(() =>
  import('./pages/Notifications').then((m) => ({ default: m.NotificationsPage })),
)
const RewardsSignupPage = lazy(() =>
  import('./pages/RewardsSignup').then((m) => ({ default: m.RewardsSignupPage })),
)
const CountryRatesPage = lazy(() =>
  import('./pages/CountryRates').then((m) => ({ default: m.CountryRatesPage })),
)
const NetworkPage = lazy(() => import('./pages/Network').then((m) => ({ default: m.NetworkPage })))
const UsersPage = lazy(() => import('./pages/Users').then((m) => ({ default: m.UsersPage })))
const UserDetailPage = lazy(() => import('./pages/UserDetail').then((m) => ({ default: m.UserDetailPage })))
const AccountsPage = lazy(() => import('./pages/Accounts').then((m) => ({ default: m.AccountsPage })))
const RestrictionsPage = lazy(() => import('./pages/Restrictions').then((m) => ({ default: m.RestrictionsPage })))
const AccountVideosPage = lazy(() => import('./pages/AccountBrowse').then((m) => ({ default: m.AccountVideosPage })))
const AccountPostsPageAll = lazy(() =>
  import('./pages/AccountBrowse').then((m) => ({ default: m.AccountPostsPageAll })),
)
const AccountFollowersPage = lazy(() =>
  import('./pages/AccountBrowse').then((m) => ({ default: m.AccountFollowersPage })),
)
const AccountFollowingPage = lazy(() =>
  import('./pages/AccountBrowse').then((m) => ({ default: m.AccountFollowingPage })),
)
const AccountBalancePage = lazy(() =>
  import('./pages/AccountTools').then((m) => ({ default: m.AccountBalancePage })),
)
const AccountPasswordPage = lazy(() =>
  import('./pages/AccountTools').then((m) => ({ default: m.AccountPasswordPage })),
)
const AccountStorePage = lazy(() => import('./pages/AccountTools').then((m) => ({ default: m.AccountStorePage })))
const AccountModerationPage = lazy(() =>
  import('./pages/AccountTools').then((m) => ({ default: m.AccountModerationPage })),
)
const AccountDevicesPage = lazy(() =>
  import('./pages/AccountTools').then((m) => ({ default: m.AccountDevicesPage })),
)
const FeatureAccessPage = lazy(() =>
  import('./pages/FeatureAccess').then((m) => ({ default: m.FeatureAccessPage })),
)
const ContactSyncPage = lazy(() =>
  import('./pages/ContactSync').then((m) => ({ default: m.ContactSyncPage })),
)
const AppVersionsPage = lazy(() =>
  import('./pages/AppVersions').then((m) => ({ default: m.AppVersionsPage })),
)
const GiftsPage = lazy(() => import('./pages/Gifts').then((m) => ({ default: m.GiftsPage })))
const StickersPage = lazy(() => import('./pages/Stickers').then((m) => ({ default: m.StickersPage })))
const BannersPage = lazy(() => import('./pages/Banners').then((m) => ({ default: m.BannersPage })))
const HelpCenterPage = lazy(() => import('./pages/HelpCenter').then((m) => ({ default: m.HelpCenterPage })))
const TermsPoliciesPage = lazy(() => import('./pages/TermsPolicies').then((m) => ({ default: m.TermsPoliciesPage })))
const StorePage = lazy(() => import('./pages/Store').then((m) => ({ default: m.StorePage })))
const FramePurchasesPage = lazy(() =>
  import('./pages/FramePurchases').then((m) => ({ default: m.FramePurchasesPage })),
)
const LevelsPage = lazy(() => import('./pages/Levels').then((m) => ({ default: m.LevelsPage })))
const LevelUsersPage = lazy(() => import('./pages/LevelUsers').then((m) => ({ default: m.LevelUsersPage })))
const LevelUserDetailPage = lazy(() =>
  import('./pages/LevelUserDetail').then((m) => ({ default: m.LevelUserDetailPage })),
)
const LivePage = lazy(() => import('./pages/Live').then((m) => ({ default: m.LivePage })))
const LiveTimePage = lazy(() => import('./pages/LiveTime').then((m) => ({ default: m.LiveTimePage })))
const LiveRewardsPage = lazy(() => import('./pages/LiveRewards').then((m) => ({ default: m.LiveRewardsPage })))
const GiftingPage = lazy(() => import('./pages/Gifting').then((m) => ({ default: m.GiftingPage })))
const WithdrawalsPage = lazy(() => import('./pages/Withdrawals').then((m) => ({ default: m.WithdrawalsPage })))
const PaymentMethodsPage = lazy(() =>
  import('./pages/PaymentMethods').then((m) => ({ default: m.PaymentMethodsPage })),
)
const RechargePage = lazy(() => import('./pages/Recharge').then((m) => ({ default: m.RechargePage })))
const SellersPage = lazy(() => import('./pages/Sellers').then((m) => ({ default: m.SellersPage })))
const SellerTransactionsPage = lazy(() =>
  import('./pages/SellerTransactions').then((m) => ({ default: m.SellerTransactionsPage })),
)
const SellerDisputesPage = lazy(() =>
  import('./pages/SellerDisputes').then((m) => ({ default: m.SellerDisputesPage })),
)
const SellerPayrollPage = lazy(() =>
  import('./pages/SellerPayroll').then((m) => ({ default: m.SellerPayrollPage })),
)
const SettingsSellersPage = lazy(() =>
  import('./pages/SettingsSellers').then((m) => ({ default: m.SettingsSellersPage })),
)
const TransferTransactionsPage = lazy(() =>
  import('./pages/TransferTransactions').then((m) => ({ default: m.TransferTransactionsPage })),
)
const TransferDisputesPage = lazy(() =>
  import('./pages/TransferDisputes').then((m) => ({ default: m.TransferDisputesPage })),
)
const SettingsTransferPage = lazy(() =>
  import('./pages/SettingsTransfer').then((m) => ({ default: m.SettingsTransferPage })),
)
const CreatorOverviewPage = lazy(() =>
  import('./pages/CreatorOverview').then((m) => ({ default: m.CreatorOverviewPage })),
)
const CreatorRulesPage = lazy(() => import('./pages/CreatorRules').then((m) => ({ default: m.CreatorRulesPage })))
const CreatorRewardsPage = lazy(() =>
  import('./pages/CreatorRewards').then((m) => ({ default: m.CreatorRewardsPage })),
)
const SettingsCreatorPage = lazy(() =>
  import('./pages/SettingsCreator').then((m) => ({ default: m.SettingsCreatorPage })),
)
const ExchangeTransactionsPage = lazy(() =>
  import('./pages/ExchangeTransactions').then((m) => ({ default: m.ExchangeTransactionsPage })),
)
const SettingsExchangePage = lazy(() =>
  import('./pages/SettingsExchange').then((m) => ({ default: m.SettingsExchangePage })),
)
const SettingsCommissionPage = lazy(() =>
  import('./pages/SettingsCommission').then((m) => ({ default: m.SettingsCommissionPage })),
)
const SettingsSalaryPage = lazy(() =>
  import('./pages/SettingsSalary').then((m) => ({ default: m.SettingsSalaryPage })),
)
const SettingsPaidContactPage = lazy(() =>
  import('./pages/SettingsPaidContact').then((m) => ({ default: m.SettingsPaidContactPage })),
)
const GameRankingPage = lazy(() => import('./pages/GameRanking').then((m) => ({ default: m.GameRankingPage })))
const PkRankingPage = lazy(() => import('./pages/PkRanking').then((m) => ({ default: m.PkRankingPage })))
const UserLedgerPage = lazy(() => import('./pages/UserLedger').then((m) => ({ default: m.UserLedgerPage })))
const UserPermissionsPage = lazy(() =>
  import('./pages/UserPermissions').then((m) => ({ default: m.UserPermissionsPage })),
)
const LegacyRolesPage = lazy(() => import('./pages/LegacyRoles').then((m) => ({ default: m.LegacyRolesPage })))

/** Who may run the (temporary) legacy role import. Mirrors the server route. */
const LEGACY_ROLES_PERMS = ['admin.assign_roles', 'memberships.create', 'admin.manage_settings']

function RequireAuth({ children }: { children: React.ReactNode }) {
  const { ready, session, can } = useAuth()
  if (!ready) return <PageLoader label="Loading session…" />
  if (!session) return <Navigate to="/login" replace />
  if (!canEnterConsole(session, can)) return <Navigate to="/forbidden" replace />
  return children
}

/** Guard: one permission, or any of a list. The server enforces the same rule; this only shapes navigation. */
function RequirePerm({ perm, anyOf, children }: { perm?: string; anyOf?: string[]; children: React.ReactNode }) {
  const { can } = useAuth()
  const ok = perm ? can(perm) : (anyOf || []).some((p) => can(p))
  if (!ok) return <Navigate to="/" replace />
  return children
}

/** Pages that any membership holder can open (their own network / requests). */
function RequireMembership({ children }: { children: React.ReactNode }) {
  const { session, can } = useAuth()
  if (!session) return <Navigate to="/login" replace />
  if (session.memberships.length === 0 && !can(DASHBOARD_PERM)) return <Navigate to="/" replace />
  return children
}

function AppRoutes() {
  return (
    <Suspense fallback={<PageLoader />}>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/join/:code/:role" element={<JoinApplyPage />} />
        <Route path="/u/:username" element={<PublicProfilePage />} />
        <Route path="/@:username" element={<PublicProfilePage />} />
        <Route path="/live/:roomId" element={<PublicLivePage />} />
        <Route path="/privacy-policy" element={<PrivacyPolicyPage />} />
        <Route path="/privacy" element={<Navigate to="/privacy-policy" replace />} />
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
          <Route
            path="users"
            element={
              <RequirePerm perm="admin.manage_users">
                <UsersPage />
              </RequirePerm>
            }
          />
          <Route
            path="users/:id"
            element={
              <RequirePerm perm="admin.manage_users">
                <UserDetailPage />
              </RequirePerm>
            }
          />
          <Route
            path="accounts"
            element={
              <RequirePerm perm="admin.manage_users">
                <AccountsPage />
              </RequirePerm>
            }
          />
          <Route
            path="restrictions"
            element={
              <RequirePerm perm="admin.manage_users">
                <RestrictionsPage />
              </RequirePerm>
            }
          />
          <Route
            path="accounts/:id/videos"
            element={
              <RequirePerm perm="admin.manage_users">
                <AccountVideosPage />
              </RequirePerm>
            }
          />
          <Route
            path="accounts/:id/posts"
            element={
              <RequirePerm perm="admin.manage_users">
                <AccountPostsPageAll />
              </RequirePerm>
            }
          />
          <Route
            path="accounts/:id/followers"
            element={
              <RequirePerm perm="admin.manage_users">
                <AccountFollowersPage />
              </RequirePerm>
            }
          />
          <Route
            path="accounts/:id/following"
            element={
              <RequirePerm perm="admin.manage_users">
                <AccountFollowingPage />
              </RequirePerm>
            }
          />
          <Route
            path="accounts/:id/balance"
            element={
              <RequirePerm perm="admin.manage_users">
                <AccountBalancePage />
              </RequirePerm>
            }
          />
          <Route
            path="accounts/:id/password"
            element={
              <RequirePerm perm="admin.manage_users">
                <AccountPasswordPage />
              </RequirePerm>
            }
          />
          <Route
            path="accounts/:id/store"
            element={
              <RequirePerm perm="admin.manage_users">
                <AccountStorePage />
              </RequirePerm>
            }
          />
          <Route
            path="accounts/:id/moderation"
            element={
              <RequirePerm perm="admin.manage_users">
                <AccountModerationPage />
              </RequirePerm>
            }
          />
          <Route
            path="accounts/:id/devices"
            element={
              <RequirePerm perm="admin.manage_users">
                <AccountDevicesPage />
              </RequirePerm>
            }
          />
          <Route
            path="gifts"
            element={
              <RequirePerm perm="finance.manage_gifts">
                <GiftsPage />
              </RequirePerm>
            }
          />
          <Route
            path="stickers"
            element={
              <RequirePerm perm="finance.manage_stickers">
                <StickersPage />
              </RequirePerm>
            }
          />
          <Route
            path="banners"
            element={
              <RequirePerm perm="finance.manage_banners">
                <BannersPage />
              </RequirePerm>
            }
          />
          <Route
            path="help"
            element={
              <RequirePerm perm="admin.manage_help">
                <HelpCenterPage />
              </RequirePerm>
            }
          />
          <Route
            path="legal"
            element={
              <RequirePerm perm="admin.manage_help">
                <TermsPoliciesPage />
              </RequirePerm>
            }
          />
          <Route
            path="store"
            element={
              <RequirePerm perm="finance.manage_store">
                <StorePage />
              </RequirePerm>
            }
          />
          <Route
            path="frame-purchases"
            element={
              <RequirePerm perm="finance.manage_store">
                <FramePurchasesPage />
              </RequirePerm>
            }
          />
          <Route
            path="live"
            element={
              <RequirePerm perm="admin.manage_live">
                <LivePage />
              </RequirePerm>
            }
          />
          <Route
            path="live-time/*"
            element={
              <RequirePerm perm="live.view_time">
                <LiveTimePage />
              </RequirePerm>
            }
          />
          <Route
            path="live-rewards/*"
            element={
              <RequirePerm perm="reward.view">
                <LiveRewardsPage />
              </RequirePerm>
            }
          />
          <Route
            path="gifting/*"
            element={
              <RequirePerm perm="gift.view">
                <GiftingPage />
              </RequirePerm>
            }
          />
          <Route
            path="withdrawals"
            element={
              <RequirePerm perm="finance.manage_withdrawals">
                <WithdrawalsPage />
              </RequirePerm>
            }
          />
          <Route
            path="payment-methods"
            element={
              <RequirePerm perm="finance.manage_withdrawals">
                <PaymentMethodsPage />
              </RequirePerm>
            }
          />
          <Route
            path="recharge"
            element={
              <RequirePerm perm="finance.manage_recharge">
                <RechargePage />
              </RequirePerm>
            }
          />
          <Route
            path="sellers"
            element={
              <RequirePerm anyOf={['sellers.manage', 'sellers.view']}>
                <SellersPage />
              </RequirePerm>
            }
          />
          <Route
            path="sellers/transactions"
            element={
              <RequirePerm anyOf={['sellers.manage', 'sellers.view']}>
                <SellerTransactionsPage />
              </RequirePerm>
            }
          />
          <Route
            path="sellers/disputes"
            element={
              <RequirePerm anyOf={['sellers.manage', 'sellers.view']}>
                <SellerDisputesPage />
              </RequirePerm>
            }
          />
          <Route
            path="sellers/payroll"
            element={
              <RequirePerm anyOf={['sellers.manage', 'sellers.view']}>
                <SellerPayrollPage />
              </RequirePerm>
            }
          />
          <Route
            path="settings/sellers"
            element={
              <RequirePerm anyOf={['sellers.manage', 'admin.manage_settings']}>
                <SettingsSellersPage />
              </RequirePerm>
            }
          />
          <Route
            path="transfers"
            element={
              <RequirePerm anyOf={['transfer.manage', 'transfer.view']}>
                <TransferTransactionsPage />
              </RequirePerm>
            }
          />
          <Route
            path="transfers/disputes"
            element={
              <RequirePerm anyOf={['transfer.manage', 'transfer.view']}>
                <TransferDisputesPage />
              </RequirePerm>
            }
          />
          <Route
            path="settings/transfer"
            element={
              <RequirePerm anyOf={['transfer.manage', 'admin.manage_settings']}>
                <SettingsTransferPage />
              </RequirePerm>
            }
          />
          <Route
            path="creator"
            element={
              <RequirePerm anyOf={['creator.manage', 'creator.view']}>
                <CreatorOverviewPage />
              </RequirePerm>
            }
          />
          <Route
            path="creator/rules"
            element={
              <RequirePerm anyOf={['creator.manage', 'creator.view']}>
                <CreatorRulesPage />
              </RequirePerm>
            }
          />
          <Route
            path="creator/rewards"
            element={
              <RequirePerm anyOf={['creator.manage', 'creator.view']}>
                <CreatorRewardsPage />
              </RequirePerm>
            }
          />
          <Route
            path="settings/creator"
            element={
              <RequirePerm anyOf={['creator.manage', 'admin.manage_settings']}>
                <SettingsCreatorPage />
              </RequirePerm>
            }
          />
          <Route
            path="exchanges"
            element={
              <RequirePerm anyOf={['exchange.manage', 'exchange.view']}>
                <ExchangeTransactionsPage />
              </RequirePerm>
            }
          />
          <Route
            path="settings/exchange"
            element={
              <RequirePerm anyOf={['exchange.manage', 'admin.manage_settings']}>
                <SettingsExchangePage />
              </RequirePerm>
            }
          />
          <Route
            path="settings/commission"
            element={
              <RequirePerm anyOf={['commission.manage']}>
                <SettingsCommissionPage />
              </RequirePerm>
            }
          />
          <Route
            path="settings/salary"
            element={
              <RequirePerm anyOf={['salary.manage', 'finance.manage_withdrawals', 'admin.manage_settings']}>
                <SettingsSalaryPage />
              </RequirePerm>
            }
          />
          <Route
            path="settings/paid-contact"
            element={
              <RequirePerm anyOf={['paid_contact.manage', 'finance.manage_withdrawals', 'admin.manage_settings']}>
                <SettingsPaidContactPage />
              </RequirePerm>
            }
          />
          <Route
            path="game-ranking"
            element={
              <RequirePerm anyOf={['gamerank.manage', 'gamerank.view', 'admin.manage_settings']}>
                <GameRankingPage />
              </RequirePerm>
            }
          />
          <Route
            path="pk-ranking"
            element={
              <RequirePerm anyOf={['pkrank.manage', 'pkrank.view', 'admin.manage_settings']}>
                <PkRankingPage />
              </RequirePerm>
            }
          />
          <Route
            path="users/:id/ledger"
            element={
              <RequirePerm perm="finance.view_ledger">
                <UserLedgerPage />
              </RequirePerm>
            }
          />
          <Route
            path="users/:id/permissions"
            element={
              <RequirePerm perm="admin.manage_permissions">
                <UserPermissionsPage />
              </RequirePerm>
            }
          />
          <Route
            path="levels"
            element={
              <RequirePerm perm="finance.manage_levels">
                <LevelsPage />
              </RequirePerm>
            }
          />
          <Route
            path="level-users"
            element={
              <RequirePerm perm="finance.manage_levels">
                <LevelUsersPage />
              </RequirePerm>
            }
          />
          <Route
            path="level-users/:id"
            element={
              <RequirePerm perm="finance.manage_levels">
                <LevelUserDetailPage />
              </RequirePerm>
            }
          />
          <Route
            path="roles/:ref?"
            element={
              <RequirePerm perm="roles.view">
                <RolesPage />
              </RequirePerm>
            }
          />
          <Route path="role-applications" element={<Navigate to="/approvals" replace />} />
          <Route
            path="approvals/:id?"
            element={
              <RequirePerm anyOf={['requests.approve', 'requests.view', 'memberships.create']}>
                <ApprovalsPage />
              </RequirePerm>
            }
          />
          <Route
            path="faces"
            element={
              <RequirePerm anyOf={['faces.review', 'requests.approve']}>
                <FacesPage />
              </RequirePerm>
            }
          />
          <Route
            path="legacy-roles"
            element={
              <RequirePerm anyOf={LEGACY_ROLES_PERMS}>
                <LegacyRolesPage />
              </RequirePerm>
            }
          />
          <Route
            path="members"
            element={
              <RequirePerm perm="memberships.view">
                <MembersPage />
              </RequirePerm>
            }
          />
          <Route
            path="members/:id"
            element={
              <RequirePerm perm="memberships.view">
                <MemberDetailPage />
              </RequirePerm>
            }
          />
          <Route
            path="audit"
            element={
              <RequirePerm perm="audit.view">
                <AuditPage />
              </RequirePerm>
            }
          />
          <Route
            path="permissions"
            element={
              <RequirePerm perm="admin.manage_permissions">
                <PermissionsPage />
              </RequirePerm>
            }
          />
          <Route
            path="feature-access"
            element={
              <RequirePerm perm="access.manage_features">
                <FeatureAccessPage />
              </RequirePerm>
            }
          />
          <Route
            path="contact-sync"
            element={
              <RequirePerm perm="contacts.view_sync">
                <ContactSyncPage />
              </RequirePerm>
            }
          />
          <Route
            path="app-versions"
            element={
              <RequirePerm perm="app.manage_versions">
                <AppVersionsPage />
              </RequirePerm>
            }
          />
          <Route
            path="settings/*"
            element={
              <RequirePerm perm="admin.manage_settings">
                <SettingsPage />
              </RequirePerm>
            }
          />
          <Route
            path="notifications/:id?"
            element={
              <RequirePerm perm="admin.send_push">
                <NotificationsPage />
              </RequirePerm>
            }
          />
          <Route
            path="rewards/signup"
            element={
              <RequirePerm perm="finance.manage_store">
                <RewardsSignupPage />
              </RequirePerm>
            }
          />
          <Route
            path="dollar-rates"
            element={
              <RequirePerm perm="finance.manage_coin_rates">
                <CountryRatesPage />
              </RequirePerm>
            }
          />
          <Route path="rewards/rates" element={<Navigate to="/dollar-rates" replace />} />
          <Route
            path="network"
            element={
              <RequireMembership>
                <NetworkPage />
              </RequireMembership>
            }
          />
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
