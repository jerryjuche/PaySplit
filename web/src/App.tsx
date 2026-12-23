import { useEffect } from 'react'
import { BrowserRouter, Link, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { AuthProvider, useAuth } from './auth'
import { LiveUpdatesProvider } from './live'
import { GuestOnly, RequireAdmin, RequireAuth } from './components/Protected'
import { AdminShell } from './components/AdminShell'
import { CustomerShell } from './components/CustomerShell'
import { ActivityPage } from './pages/ActivityPage'
import { AdminLoginPage } from './pages/AdminLoginPage'
import { AdminOperationsPage } from './pages/AdminOperationsPage'
import { AdminPage } from './pages/AdminPage'
import { AdminSettingsPage } from './pages/AdminSettingsPage'
import { AdminUserDetailPage } from './pages/AdminUserDetailPage'
import { AdminUsersPage } from './pages/AdminUsersPage'
import { BeneficiariesPage } from './pages/BeneficiariesPage'
import { DashboardPage } from './pages/DashboardPage'
import { NotificationsListPage } from './pages/NotificationsPage'
import { KYCPage } from './pages/KYCPage'
import { IntroVideoPage } from './pages/IntroVideoPage'
import { LandingPage } from './pages/LandingPage'
import { LoginPage } from './pages/LoginPage'
import { OnboardingPage } from './pages/OnboardingPage'
import { ForgotPasswordPage, ResetLinkRedirect, ResetPasswordPage } from './pages/PasswordPages'
import { RegisterPage } from './pages/RegisterPage'
import { RulesPage } from './pages/RulesPage'
import { SalaryPartitionsPage } from './pages/SalaryPartitionsPage'
import { SettingsPage } from './pages/SettingsPage'
import {
  AccountDetailsPage,
  ChangePasswordPage,
  DeviceManagementPage,
  NotificationsPage,
  ProfileDetailsPage,
  ProfilePage,
} from './pages/ProfilePages'
import { VerifyEmailPage } from './pages/VerifyEmailPage'
import { WalletsPage } from './pages/WalletsPage'
import { WelcomePage } from './pages/WelcomePage'
import { Loading } from './ui'

function RouteScrollReset() {
  const { pathname } = useLocation()
  useEffect(() => {
    if ('scrollRestoration' in window.history) window.history.scrollRestoration = 'manual'
    window.scrollTo(0, 0)
    document.documentElement.scrollTop = 0
    document.body.scrollTop = 0
    document.querySelectorAll<HTMLElement>('.m-body, .adm-main, .c-main, .adm-modal-body').forEach((el) => {
      el.scrollTop = 0
    })
  }, [pathname])
  return null
}

function HomeRedirect() {
  const { user, loading } = useAuth()
  if (loading) return <Loading />
  if (!user) return <LandingPage />
  return <Navigate to={user.role === 'admin' ? '/admin' : '/dashboard'} replace />
}

function NotFound() {
  return (
    <div className="centered-page">
      <div className="auth-card">
        <h2>Page not found</h2>
        <p className="muted">That page does not exist in the console.</p>
        <Link to="/" className="btn btn-primary">
          Go home
        </Link>
      </div>
    </div>
  )
}

export default function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <LiveUpdatesProvider>
        <RouteScrollReset />
        <Routes>
          <Route path="/" element={<HomeRedirect />} />
          <Route path="/landing" element={<LandingPage />} />
          <Route path="/intro" element={<IntroVideoPage />} />
          <Route
            path="/login"
            element={
              <GuestOnly>
                <LoginPage />
              </GuestOnly>
            }
          />
          <Route
            path="/register"
            element={
              <GuestOnly>
                <RegisterPage />
              </GuestOnly>
            }
          />
          <Route path="/forgot-password" element={<ForgotPasswordPage />} />
          <Route path="/reset-password" element={<ResetPasswordPage />} />
          <Route path="/auth-test" element={<ResetLinkRedirect />} />
          <Route path="/verify" element={<VerifyEmailPage />} />
          <Route
            path="/welcome"
            element={
              <RequireAuth>
                <WelcomePage />
              </RequireAuth>
            }
          />
          <Route
            element={
              <RequireAuth>
                <CustomerShell />
              </RequireAuth>
            }
          >
            <Route path="/dashboard" element={<DashboardPage />} />
            <Route path="/notifications" element={<NotificationsListPage />} />
            <Route path="/activity" element={<ActivityPage />} />
            <Route path="/wallets" element={<WalletsPage />} />
            <Route path="/beneficiaries" element={<BeneficiariesPage />} />
            <Route path="/rules" element={<RulesPage />} />
            <Route path="/profile" element={<ProfilePage />} />
            <Route path="/salary-partitions" element={<SalaryPartitionsPage />} />
            <Route path="/kyc" element={<KYCPage />} />
            <Route path="/onboarding" element={<OnboardingPage />} />
          </Route>
          <Route
            path="/profile/details"
            element={
              <RequireAuth>
                <ProfileDetailsPage />
              </RequireAuth>
            }
          />
          <Route
            path="/profile/account-details"
            element={
              <RequireAuth>
                <AccountDetailsPage />
              </RequireAuth>
            }
          />
          <Route
            path="/profile/password"
            element={
              <RequireAuth>
                <ChangePasswordPage />
              </RequireAuth>
            }
          />
          <Route
            path="/profile/notifications"
            element={
              <RequireAuth>
                <NotificationsPage />
              </RequireAuth>
            }
          />
          <Route
            path="/profile/devices"
            element={
              <RequireAuth>
                <DeviceManagementPage />
              </RequireAuth>
            }
          />
          
          <Route
            path="/settings"
            element={
              <RequireAuth>
                <SettingsPage />
              </RequireAuth>
            }
          />
          <Route path="/admin/login" element={<AdminLoginPage />} />
          <Route
            element={
              <RequireAuth>
                <RequireAdmin>
                  <AdminShell />
                </RequireAdmin>
              </RequireAuth>
            }
          >
            <Route path="/admin" element={<AdminPage />} />
            <Route path="/admin/users" element={<AdminUsersPage />} />
            <Route path="/admin/users/:id" element={<AdminUserDetailPage />} />
            <Route path="/admin/operations" element={<AdminOperationsPage />} />
            <Route path="/admin/settings" element={<AdminSettingsPage />} />
          </Route>
          <Route path="*" element={<NotFound />} />
        </Routes>
        </LiveUpdatesProvider>
      </AuthProvider>
    </BrowserRouter>
  )
}
