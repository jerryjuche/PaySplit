import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { m } from 'motion/react'
import { api } from '../api'
import { useAuth } from '../auth'
import { MobileShell } from '../components/MobileShell'
import { fadeUp, stagger } from '../motion'
import type { KYCStatus, User, VirtualAccount } from '../types'
import { Alert, Badge, Card, Loading, PageHeader, StatusBadge, formatDate } from '../ui'

export function OnboardingPage() {
  return (
    <MobileShell title="Setup Checklist" backTo="/dashboard">
      <OnboardingContent />
    </MobileShell>
  )
}

function OnboardingContent() {
  const { user, setUser } = useAuth()
  const [kyc, setKyc] = useState<KYCStatus | null>(null)
  const [va, setVa] = useState<VirtualAccount | null>(null)
  const [loading, setLoading] = useState(true)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')

  useEffect(() => {
    let active = true
    Promise.all([api.me(), api.kycStatus(), api.virtualAccount().catch(() => null)])
      .then(([meRes, kycRes, vaRes]) => {
        if (!active) return
        setUser(meRes.user)
        setKyc(kycRes)
        setVa(vaRes?.virtual_account ?? null)
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : 'Could not load your setup checklist.')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [setUser])

  if (loading) return <Loading label="Loading setup checklist…" />

  const currentUser = user as User | null
  const profileComplete = Boolean(
    currentUser?.first_name && currentUser?.last_name && currentUser?.phone && currentUser?.country,
  )
  const kycStatus = kyc?.kyc_status ?? currentUser?.kyc_status ?? ''
  const kycApproved = kycStatus === 'approved'

  return (
    <>
      <PageHeader
        eyebrow="Setup"
        title="Setup checklist"
        description="Track your account setup. Each step takes only a few minutes."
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
        <Step done={profileComplete} index="2" title="Profile basics">
          <span className="muted">
            {profileComplete ? 'Your phone and country are saved.' : 'Add your phone and country for verification.'}
          </span>
          {!profileComplete ? <Link to="/kyc">Complete profile →</Link> : null}
        </Step>
        <Step done={kycApproved} index="3" title="Verify identity">
          <span className="muted">
            {kycApproved ? 'Your identity and face check are approved.' : 'Verify your BVN or NIN and complete a face check.'}
          </span>
          {!kycApproved ? <Link to="/kyc">Open verification →</Link> : null}
        </Step>
        <Step done={Boolean(va)} index="4" title="Salary account">
          <span className="muted">
            {va
              ? `${va.bank_name} · ${va.account_number}`
              : kycApproved
                ? 'Add your BVN or NIN to create your dedicated account number.'
                : 'Available after identity verification.'}
          </span>
          {!va && kycApproved ? <Link to="/kyc">Add BVN or NIN →</Link> : null}
        </Step>
      </m.div>

      <div className="grid two">
        <Card
          title="Identity verification"
          action={<StatusBadge status={kyc?.kyc_status ?? currentUser?.kyc_status ?? 'not_started'} />}
        >
          <div className="detail-list">
            <div>
              <span className="muted">Identity check</span>
              <StatusBadge status={kyc?.id_check_status ?? 'not_started'} />
            </div>
            <div>
              <span className="muted">Face check</span>
              <StatusBadge status={kyc?.liveness_status ?? 'not_started'} />
            </div>
            <div>
              <span className="muted">Overall status</span>
              <StatusBadge status={kyc?.kyc_status ?? currentUser?.kyc_status ?? 'not_started'} />
            </div>
          </div>
          {kycApproved ? (
            <div className="approved-panel">
              <div className="approved-mark">✓</div>
              <div>
                <strong>Identity approved</strong>
                <p className="muted">
                  {va
                    ? 'Your salary account is ready for salary payments.'
                    : 'Add your BVN or NIN to create your salary account and activate split rules.'}
                </p>
                <Link to="/kyc" className="text-link">
                  View verification details →
                </Link>
              </div>
            </div>
          ) : (
            <div className="checklist-card-action">
              <Link to="/kyc" className="btn btn-primary btn-block">
                {kyc?.kyc_status === 'in_progress' ? 'Continue verification' : 'Start verification'}
              </Link>
            </div>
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
              {kycApproved ? (
                <div>
                  <Badge tone="success">Ready for salary payments</Badge>
                </div>
              ) : null}
            </div>
          ) : kycApproved ? (
            <div className="checklist-card-action">
              <p className="muted">Add your BVN or NIN after identity approval to create your salary account.</p>
              <Link to="/kyc" className="btn btn-primary btn-block">
                Add BVN or NIN
              </Link>
            </div>
          ) : (
            <>
              <p className="muted">Your salary account is created after your identity and face checks pass.</p>
              <p className="muted small checklist-card-hint">
                Complete verification first. <Link to="/kyc">Open verification →</Link>
              </p>
            </>
          )}
        </Card>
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
