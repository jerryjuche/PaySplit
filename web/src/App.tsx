import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { AuthProvider, useAuth } from './auth'
import { LiveUpdatesProvider } from './live'
import { GuestOnly, RequireAdmin, RequireAuth } from './components/Protected'
import { Layout } from './components/Layout'
import { ActivityPage } from './pages/ActivityPage'
import { AdminPage } from './pages/AdminPage'
import { BeneficiariesPage } from './pages/BeneficiariesPage'
import { DashboardPage } from './pages/DashboardPage'
import { KYCPage } from './pages/KYCPage'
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

function HomeRedirect() {
  const { user, loading } = useAuth()
  if (loading) return <Loading />
  if (!user) return <Navigate to="/login" replace />
  return <Navigate to={user.role === 'admin' ? '/admin' : '/dashboard'} replace />
}

function NotFound() {
  return (
    <div className="centered-page">
      <div className="auth-card">
        <h2>Page not found</h2>
        <p className="muted">That page does not exist in the console.</p>
        <a href="/" className="btn btn-primary">
          Go home
        </a>
      </div>
    </div>
  )
}

export default function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <LiveUpdatesProvider>
        <Routes>
          <Route path="/" element={<HomeRedirect />} />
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
            path="/dashboard"
            element={
              <RequireAuth>
                <DashboardPage />
              </RequireAuth>
            }
          />
          <Route
            path="/profile"
            element={
              <RequireAuth>
                <ProfilePage />
              </RequireAuth>
            }
          />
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
            path="/onboarding"
            element={
              <RequireAuth>
                <OnboardingPage />
              </RequireAuth>
            }
          />
          <Route
            path="/kyc"
            element={
              <RequireAuth>
                <KYCPage />
              </RequireAuth>
            }
          />
          <Route
            path="/beneficiaries"
            element={
              <RequireAuth>
                <BeneficiariesPage />
              </RequireAuth>
            }
          />
          <Route
            path="/salary-partitions"
            element={
              <RequireAuth>
                <SalaryPartitionsPage />
              </RequireAuth>
            }
          />
          <Route
            path="/wallets"
            element={
              <RequireAuth>
                <WalletsPage />
              </RequireAuth>
            }
          />
          <Route
            path="/rules"
            element={
              <RequireAuth>
                <RulesPage />
              </RequireAuth>
            }
          />
          <Route
            path="/activity"
            element={
              <RequireAuth>
                <ActivityPage />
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
          <Route
            element={
              <RequireAuth>
                <Layout />
              </RequireAuth>
            }
          >
            <Route
              path="/admin"
              element={
                <RequireAdmin>
                  <AdminPage />
                </RequireAdmin>
              }
            />
          </Route>
          <Route path="*" element={<NotFound />} />
        </Routes>
        </LiveUpdatesProvider>
      </AuthProvider>
    </BrowserRouter>
  )
}
