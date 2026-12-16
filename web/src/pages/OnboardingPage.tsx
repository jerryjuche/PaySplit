import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { m } from 'motion/react'
import { api } from '../api'
import { useAuth } from '../auth'
import { fadeUp, stagger } from '../motion'
import type { KYCStatus, User, VirtualAccount } from '../types'
import {
  Alert,
  Badge,
  Button,
  Card,
  Field,
  Input,
  Loading,
  PageHeader,
  StatusBadge,
  formatDate,
} from '../ui'

export function OnboardingPage() {
  const { user, setUser } = useAuth()
  const [kyc, setKyc] = useState<KYCStatus | null>(null)
  const [va, setVa] = useState<VirtualAccount | null>(null)
  const [profile, setProfile] = useState({
    first_name: user?.first_name ?? '',
    last_name: user?.last_name ?? '',
    phone: user?.phone ?? '',
    country: user?.country ?? 'NG',
    expected_salary_day: String(user?.expected_salary_day ?? ''),
  })
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [creating, setCreating] = useState(false)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')

  useEffect(() => {
    let active = true
    Promise.all([
      api.me(),
      api.kycStatus(),
      api.virtualAccount().catch(() => null),
    ])
      .then(([meRes, kycRes, vaRes]) => {
        if (!active) return
        setUser(meRes.user)
        setKyc(kycRes)
        setVa(vaRes?.virtual_account ?? null)
        setProfile({
          first_name: meRes.user.first_name ?? '',
          last_name: meRes.user.last_name ?? '',
          phone: meRes.user.phone ?? '',
          country: meRes.user.country ?? 'NG',
          expected_salary_day: meRes.user.expected_salary_day
            ? String(meRes.user.expected_salary_day)
            : '',
        })
      })
      .catch((err) => setError(err instanceof Error ? err.message : 'Could not load onboarding.'))
      .finally(() => active && setLoading(false))
    return () => {
      active = false
    }
  }, [setUser])

  async function saveProfile(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    setSaving(true)
    try {
      const res = await api.updateMe({
        first_name: profile.first_name.trim(),
        last_name: profile.last_name.trim(),
        phone: profile.phone.trim(),
        country: profile.country.trim(),
        expected_salary_day: profile.expected_salary_day ? Number(profile.expected_salary_day) : undefined,
      })
      setUser(res.user)
      setNotice('Profile saved.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save your profile.')
    } finally {
      setSaving(false)
    }
  }

  async function createSalaryAccount() {
    setError('')
    setNotice('')
    setCreating(true)
    try {
      const res = await api.createVirtualAccount()
      setVa(res.virtual_account)
      setNotice('Salary account created.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create the salary account.')
    } finally {
      setCreating(false)
    }
  }

  if (loading) return <Loading label="Loading onboarding…" />

  const currentUser = user as User | null
  const profileComplete = Boolean(
    currentUser?.first_name && currentUser?.last_name && currentUser?.phone && currentUser?.country,
  )
  const kycStatus = kyc?.kyc_status ?? currentUser?.kyc_status ?? ''
  const kycApproved = kycStatus === 'verified' || kycStatus === 'approved'

  return (
    <>
      <PageHeader
        eyebrow="Onboarding"
        title="Get your salary ready"
        description="Finish these three steps once. PaySplit handles the rest on payday."
      />
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error ? <Alert tone="danger">{error}</Alert> : null}

      <m.div className="checklist" variants={stagger} initial="hidden" animate="show">
        <Step done={Boolean(currentUser?.email_verified)} index="1" title="Verify email">
          <span className="muted">
            {currentUser?.email_verified
              ? 'Your email is confirmed.'
              : 'Check your inbox and enter the 6-digit code.'}
          </span>
          {!currentUser?.email_verified ? <Link to="/verify">Verify now →</Link> : null}
        </Step>
        <Step done={profileComplete} index="2" title="Complete profile">
          <span className="muted">Names, phone and country are needed before KYC.</span>
        </Step>
        <Step done={kycApproved} index="3" title="Verify identity">
          <span className="muted">
            {kycApproved ? 'Identity verified with Dojah.' : 'Use your BVN or NIN to verify.'}
          </span>
          {!kycApproved ? <Link to="/kyc">Open verification →</Link> : null}
        </Step>
        <Step done={Boolean(va)} index="4" title="Salary account">
          <span className="muted">
            {va ? `${va.bank_name} · ${va.account_number}` : 'Create your dedicated account number.'}
          </span>
        </Step>
      </m.div>

      <div className="grid two">
        <Card title="Your details">
          <form onSubmit={saveProfile} className="stack">
            <div className="form-grid two">
              <Field label="First name">
                <Input
                  value={profile.first_name}
                  onChange={(e) => setProfile((p) => ({ ...p, first_name: e.target.value }))}
                  required
                />
              </Field>
              <Field label="Last name">
                <Input
                  value={profile.last_name}
                  onChange={(e) => setProfile((p) => ({ ...p, last_name: e.target.value }))}
                  required
                />
              </Field>
            </div>
            <Field label="Phone number">
              <Input
                value={profile.phone}
                onChange={(e) => setProfile((p) => ({ ...p, phone: e.target.value }))}
                placeholder="080..."
                required
              />
            </Field>
            <div className="form-grid two">
              <Field label="Country">
                <Input
                  value={profile.country}
                  onChange={(e) => setProfile((p) => ({ ...p, country: e.target.value.toUpperCase() }))}
                  maxLength={2}
                  required
                />
              </Field>
              <Field label="Expected salary day" hint="1–31, used for reminders.">
                <Input
                  type="number"
                  min={1}
                  max={31}
                  value={profile.expected_salary_day}
                  onChange={(e) => setProfile((p) => ({ ...p, expected_salary_day: e.target.value }))}
                />
              </Field>
            </div>
            <Button type="submit" loading={saving}>
              Save profile
            </Button>
          </form>
        </Card>

        <div className="stack gap">
          <Card
            title="Identity verification"
            action={<StatusBadge status={kyc?.kyc_status ?? currentUser?.kyc_status ?? 'not_started'} />}
          >
            <div className="detail-list">
              <div>
                <span className="muted">ID check</span>
                <StatusBadge status={kyc?.id_check_status ?? 'not_started'} />
              </div>
              <div>
                <span className="muted">Liveness</span>
                <StatusBadge status={kyc?.liveness_status ?? 'not_started'} />
              </div>
            </div>
            {!kycApproved ? (
              <Link to="/kyc" className="btn btn-primary btn-block">
                {kyc?.kyc_status === 'in_progress' ? 'Continue verification' : 'Start verification'}
              </Link>
            ) : (
              <Badge tone="success">Approved</Badge>
            )}
          </Card>

          <Card title="Salary account" action={va ? <StatusBadge status={va.status} /> : null}>
            {va ? (
              <div className="stack">
                <div className="account-number">{va.account_number}</div>
                <div className="muted">
                  {va.bank_name} · {va.account_name}
                </div>
                <div className="muted small">Created {formatDate(va.created_at)}</div>
              </div>
            ) : (
              <>
                <p className="muted">Your salary account is created after KYC approval.</p>
                <Button onClick={createSalaryAccount} loading={creating} disabled={!kycApproved} className="btn-block">
                  Create salary account
                </Button>
                {!kycApproved ? <p className="muted small">Verify identity first.</p> : null}
              </>
            )}
          </Card>
        </div>
      </div>
    </>
  )
}

function Step({
  done,
  index,
  title,
  children,
}: {
  done: boolean
  index: string
  title: string
  children: React.ReactNode
}) {
  return (
    <m.div variants={fadeUp} className={`checklist-item ${done ? 'done' : ''}`}>
      <div className="check-circle">{done ? '✓' : index}</div>
      <div className="grow">
        <strong>{title}</strong>
        {children}
      </div>
    </m.div>
  )
}
