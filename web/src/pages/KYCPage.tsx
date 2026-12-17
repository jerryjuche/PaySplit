import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { useAuth } from '../auth'
import { useLiveEvent } from '../live'
import { MobileShell } from '../components/MobileShell'
import type { KYCStatus, VirtualAccount } from '../types'
import {
  Alert,
  Badge,
  Button,
  Card,
  Field,
  Input,
  Loading,
  PageHeader,
  Select,
  StatusBadge,
  titleCase,
} from '../ui'

type Step = 1 | 2 | 3
type IdType = 'bvn' | 'nin'

const RETRY_STATUSES = new Set(['action_required', 'rejected', 'reverification_required'])

const STEPS: Array<{ step: Step; label: string }> = [
  { step: 1, label: 'Profile Basics' },
  { step: 2, label: 'Identity Check' },
  { step: 3, label: 'Face Check' },
]

function localPhone(raw: string): string {
  const digits = raw.replace(/\D/g, '')
  if (digits.length === 13 && digits.startsWith('234')) return digits.slice(3)
  if (digits.length === 11 && digits.startsWith('0')) return digits.slice(1)
  if (digits.length === 10) return digits
  return ''
}

function formatPhone(digits: string): string {
  return [digits.slice(0, 3), digits.slice(3, 6), digits.slice(6, 10)].filter(Boolean).join(' ')
}

function cleanPhoneInput(raw: string): string {
  let digits = raw.replace(/\D/g, '')
  if (digits.startsWith('234') && digits.length > 3) digits = digits.slice(3)
  else if (digits.startsWith('0')) digits = digits.slice(1)
  return digits.slice(0, 10)
}

function startStep(status: KYCStatus): Step {
  if (!status.profile_complete || !status.country_supported) return 1
  // Identity check must pass before the face check (FR-04).
  if (status.id_check_status !== 'passed') return 2
  return 3
}

function retryCopy(status: string): { title: string; body: string } {
  if (status === 'reverification_required') {
    return {
      title: 'Please complete verification again',
      body: 'We need a fresh identity and face check before your salary account can be used. This usually takes about 3 minutes.',
    }
  }
  if (status === 'action_required') {
    return {
      title: 'More information needed',
      body: 'A verification step needs another attempt. Check your details, then try again.',
    }
  }
  return {
    title: 'Verification not approved',
    body: 'We could not confirm your identity. Check your details, then try again.',
  }
}

export function KYCPage() {
  return (
    <MobileShell title="Profile Verification" backTo="/dashboard">
      <KYCContent />
    </MobileShell>
  )
}

function KYCContent() {
  const { user, refreshUser, setUser } = useAuth()
  const [status, setStatus] = useState<KYCStatus | null>(null)
  const [step, setStep] = useState<Step>(1)
  const [phoneDigits, setPhoneDigits] = useState('')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [refreshing, setRefreshing] = useState(false)
  const [savingProfile, setSavingProfile] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [hostedUrl, setHostedUrl] = useState('')
  const [retryOpen, setRetryOpen] = useState(false)
  const [va, setVa] = useState<VirtualAccount | null>(null)
  const [loadingAccount, setLoadingAccount] = useState(false)
  const [accountIdType, setAccountIdType] = useState<IdType>('bvn')
  const [accountIdNumber, setAccountIdNumber] = useState('')
  const [creatingAccount, setCreatingAccount] = useState(false)
  const [idType, setIdType] = useState<IdType>('bvn')
  const [idNumber, setIdNumber] = useState('')
  const [verifyingId, setVerifyingId] = useState(false)
  const initialized = useRef(false)
  const statusRef = useRef<KYCStatus | null>(null)
  const checkingRef = useRef(false)

  async function loadVirtualAccount() {
    setLoadingAccount(true)
    try {
      const res = await api.virtualAccount()
      setVa(res.virtual_account)
    } catch {
      setVa(null)
    } finally {
      setLoadingAccount(false)
    }
  }

  async function load(autoCheck = false) {
    try {
      const res = await api.kycStatus()
      statusRef.current = res
      setStatus(res)
      setHostedUrl(res.hosted_url || '')
      if (!initialized.current) {
        setStep(startStep(res))
        initialized.current = true
      }
      if (res.kyc_status === 'approved') {
        await refreshUser()
        void loadVirtualAccount()
      }
      if (autoCheck && res.kyc_status === 'in_progress' && res.hosted_url) void silentRefresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load verification status.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Live KYC events replace the need to refresh or poll.
  useLiveEvent((event) => {
    if (event.type === 'kyc.updated' || event.type === 'account.updated') void load()
  })

  useEffect(() => {
    statusRef.current = status
  }, [status])

  useEffect(() => {
    setPhoneDigits(localPhone(user?.phone ?? ''))
  }, [user?.phone])

  useEffect(() => {
    function checkOnReturn() {
      if (document.visibilityState === 'visible') void silentRefresh()
    }
    window.addEventListener('focus', checkOnReturn)
    document.addEventListener('visibilitychange', checkOnReturn)
    return () => {
      window.removeEventListener('focus', checkOnReturn)
      document.removeEventListener('visibilitychange', checkOnReturn)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  function goToStep(next: Step) {
    setError('')
    setNotice('')
    setStep(next)
    initialized.current = true
  }

  async function saveProfile(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    if (phoneDigits.length !== 10) {
      setError('Enter a 10-digit Nigerian mobile number.')
      return
    }
    setSavingProfile(true)
    try {
      const res = await api.updateMe({ phone: `+234${phoneDigits}`, country: 'NG' })
      setUser(res.user)
      await load()
      setStep(2)
      initialized.current = true
      setNotice('Profile basics saved. Next, verify your BVN or NIN.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save your profile basics.')
    } finally {
      setSavingProfile(false)
    }
  }

  async function verifyIdentity(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    const label = idType === 'bvn' ? 'BVN' : 'NIN'
    if (idNumber.length !== 11) {
      setError(`Enter your 11-digit ${label}.`)
      return
    }
    setVerifyingId(true)
    try {
      await api.verifyKYC({ id_type: idType, id_number: idNumber })
      setIdNumber('')
      await load()
      await refreshUser()
      setStep(3)
      initialized.current = true
      setNotice('Identity check passed. Continue to the face check.')
    } catch (err) {
      setError(err instanceof Error ? err.message : `Could not verify your ${label}.`)
    } finally {
      setVerifyingId(false)
    }
  }

  async function initiate() {
    setError('')
    setNotice('')
    setBusy(true)
    try {
      const res = await api.initiateKYC()
      setHostedUrl(res.hosted_url || '')
      setStatus((prev) =>
        prev
          ? {
              ...prev,
              kyc_status: res.kyc_status || 'in_progress',
              id_type: res.id_type || prev.id_type || 'bvn',
              hosted_url: res.hosted_url || '',
              sandbox_mode: res.sandbox_mode ?? prev.sandbox_mode,
            }
          : prev,
      )
      setRetryOpen(false)
      setStep(3)
      initialized.current = true
      await load()
      await refreshUser()
      setNotice('Your secure face check is ready. Open the verification page to continue.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not start the face check.')
    } finally {
      setBusy(false)
    }
  }

  async function silentRefresh() {
    const current = statusRef.current
    if (!current || checkingRef.current) return
    if (!current.hosted_url) return
    if (!['in_progress', 'pending_review', 'pending'].includes(current.kyc_status)) return
    checkingRef.current = true
    setRefreshing(true)
    try {
      const res = await api.refreshKYC()
      statusRef.current = res
      setStatus(res)
      setHostedUrl(res.hosted_url || '')
      if (res.kyc_status === 'approved') {
        await refreshUser()
        void loadVirtualAccount()
      }
    } catch {
      // Background checks stay quiet. The manual Check button shows errors.
    } finally {
      setRefreshing(false)
      checkingRef.current = false
    }
  }

  async function checkStatus() {
    setError('')
    setNotice('')
    setRefreshing(true)
    try {
      const res = await api.refreshKYC()
      statusRef.current = res
      setStatus(res)
      setHostedUrl(res.hosted_url || '')
      if (res.kyc_status === 'approved') {
        await refreshUser()
        await loadVirtualAccount()
      } else if (res.kyc_status === 'pending_review' || res.kyc_status === 'pending') {
        setNotice('Verification is still in review. Check again shortly.')
      } else if (res.kyc_status === 'in_progress') {
        setNotice('Verification is still in progress. Finish the face check on the secure page, then check again.')
      } else if (RETRY_STATUSES.has(res.kyc_status)) {
        setNotice('The face check needs another attempt. Select Try again to restart.')
      } else {
        setNotice(`Status updated: ${titleCase(res.kyc_status || 'unknown')}.`)
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not refresh the verification result.')
    } finally {
      setRefreshing(false)
    }
  }

  async function createSalaryAccount(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    if (accountIdNumber.length !== 11) {
      setError(`Enter your 11-digit ${accountIdType === 'bvn' ? 'BVN' : 'NIN'}.`)
      return
    }
    setCreatingAccount(true)
    try {
      const res = await api.createVirtualAccount({ id_type: accountIdType, id_number: accountIdNumber })
      setVa(res.virtual_account)
      setAccountIdNumber('')
      setNotice('Your salary account is ready.')
      await refreshUser()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create your salary account.')
    } finally {
      setCreatingAccount(false)
    }
  }

  function startRetry() {
    setError('')
    setNotice('')
    setRetryOpen(true)
    setHostedUrl('')
    if (!status?.profile_complete || !status?.country_supported) setStep(1)
    else if (status?.id_check_status === 'passed') setStep(3)
    else setStep(2)
    initialized.current = true
  }

  if (loading) return <Loading label="Loading verification status…" />
  if (!status) {
    return (
      <>
        <PageHeader title="Profile Verification" />
        <Alert tone="danger">{error || 'No verification status available.'}</Alert>
      </>
    )
  }

  const approved = status.kyc_status === 'approved'
  const inReview = status.kyc_status === 'pending_review' || status.kyc_status === 'pending'
  const needsRetry = RETRY_STATUSES.has(status.kyc_status)
  const profileReady = status.profile_complete && status.country_supported
  const testBvn = status.sandbox_test_ids?.bvn ?? '22222222222'
  const testNin = status.sandbox_test_ids?.nin ?? '70123456789'
  const accountIdLabel = accountIdType === 'bvn' ? 'BVN' : 'NIN'
  const copy = retryCopy(status.kyc_status)

  const header = (
    <PageHeader
      eyebrow="Identity"
      title="Profile Verification"
      description="Confirm your profile, verify your BVN or NIN, complete the face check, then add your BVN or NIN to create your salary account."
      action={<StatusBadge status={status.kyc_status} />}
    />
  )

  const alerts = (
    <>
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error ? <Alert tone="danger">{error}</Alert> : null}
      {status.sandbox_mode && !approved ? (
        <Alert tone="warning">
          Sandbox mode is active. Use test BVN <strong>{testBvn}</strong> or test NIN <strong>{testNin}</strong> for the
          identity check, then complete the face check.
        </Alert>
      ) : null}
      {status.sandbox_mode && approved && !va ? (
        <Alert tone="warning">
          Sandbox mode is active. Use test BVN <strong>{testBvn}</strong> or test NIN <strong>{testNin}</strong> to
          create your salary account.
        </Alert>
      ) : null}
    </>
  )

  if (approved) {
    if (loadingAccount && !va) {
      return (
        <>
          {header}
          {alerts}
          <Loading label="Loading your salary account…" />
        </>
      )
    }

    if (!va) {
      return (
        <>
          {header}
          {alerts}
          <div className="kyc-layout">
            <div className="card kyc-wizard">
              <div className="kyc-progress" role="list" aria-label="Verification steps">
                {['Profile Basics', 'Identity Check', 'Face Check', 'Salary Account'].map((label, index) => {
                  const done = index < 3
                  const active = index === 3
                  return (
                    <div
                      key={label}
                      className={`kyc-progress-step ${done ? 'done' : active ? 'active' : ''}`}
                      role="listitem"
                      aria-current={active ? 'step' : undefined}
                    >
                      <span className="kyc-progress-track" />
                      <span className="kyc-progress-label">
                        <span className="kyc-progress-dot">{done ? <CheckIcon size={12} /> : index + 1}</span>
                        {label}
                      </span>
                    </div>
                  )
                })}
              </div>
              <div className="kyc-step-head">
                <span className="eyebrow">Final step</span>
                <h2>Create your salary account</h2>
                <p>
                  Your identity and face checks passed. Add your BVN or NIN so we can open your dedicated salary account
                  and give you an account number for salary payments.
                </p>
              </div>
              <form className="kyc-form" onSubmit={createSalaryAccount}>
                <Field label="Identity type" hint="Use the identity number linked to your bank records.">
                  <Select
                    id="salary-id-type"
                    className="kyc-select"
                    value={accountIdType}
                    onChange={(e) => {
                      setAccountIdType(e.target.value as IdType)
                      setAccountIdNumber('')
                      if (error) setError('')
                    }}
                  >
                    <option value="bvn">BVN — Bank Verification Number</option>
                    <option value="nin">NIN — National Identification Number</option>
                  </Select>
                </Field>
                <Field
                  label={`${accountIdLabel} number`}
                  hint={`Enter your 11-digit ${accountIdLabel}. We use it once to create the account and never store or log it.`}
                >
                  <Input
                    id="salary-id-number"
                    type="text"
                    autoFocus
                    inputMode="numeric"
                    autoComplete="off"
                    placeholder={accountIdLabel === 'BVN' ? '22222222222' : '70123456789'}
                    value={accountIdNumber}
                    onChange={(e) => {
                      setAccountIdNumber(e.target.value.replace(/\D/g, '').slice(0, 11))
                      if (error) setError('')
                    }}
                  />
                </Field>
                <div className="kyc-id-note">
                  <IdIcon size={19} />
                  <div>
                    <strong>Why we ask for your {accountIdLabel}</strong>
                    <p>
                      Our banking partner requires your {accountIdLabel} to open your reserved salary account. PaySplit
                      does not keep the number after the account is created.
                    </p>
                  </div>
                </div>
                <div className="kyc-actions kyc-actions-end">
                  <Button
                    type="submit"
                    className="kyc-primary"
                    loading={creatingAccount}
                    disabled={accountIdNumber.length !== 11}
                  >
                    Create salary account
                  </Button>
                </div>
              </form>
            </div>
            <aside className="stack gap">
              <Card title="Verification summary">
                <div className="kyc-summary-list">
                  <div className="kyc-summary-row">
                    <span className="kyc-summary-icon done">
                      <CheckIcon size={15} />
                    </span>
                    <div className="grow">
                      <strong>Profile basics</strong>
                      <span className="muted">Phone and country</span>
                    </div>
                    <Badge tone="success">Complete</Badge>
                  </div>
                  <div className="kyc-summary-row">
                    <span className="kyc-summary-icon done">
                      <CheckIcon size={15} />
                    </span>
                    <div className="grow">
                      <strong>Identity &amp; face check</strong>
                      <span className="muted">BVN or NIN and liveness</span>
                    </div>
                    <Badge tone="success">Passed</Badge>
                  </div>
                  <div className="kyc-summary-row">
                    <span className="kyc-summary-icon">
                      <IdIcon size={16} />
                    </span>
                    <div className="grow">
                      <strong>Salary account</strong>
                      <span className="muted">Needs BVN or NIN</span>
                    </div>
                    <Badge tone="warning">Action needed</Badge>
                  </div>
                </div>
              </Card>
              <div className="kyc-safe-note">
                <ShieldIcon size={20} />
                <div>
                  <strong>Your data is protected</strong>
                  <p>
                    We send your {accountIdLabel} to our banking partner only to create your salary account. We never
                    store or log the full number.
                  </p>
                </div>
              </div>
            </aside>
          </div>
        </>
      )
    }

    return (
      <>
        {header}
        {alerts}
        <div className="card kyc-success">
          <div className="kyc-success-badge" aria-hidden="true">
            <span>
              <CheckIcon size={42} />
            </span>
          </div>
          <h2>Salary Account Ready</h2>
          <p className="kyc-success-sub">
            Your identity is confirmed and your dedicated salary account is active. Share this account number with
            your employer to receive salary.
          </p>
          <div className="kyc-region">
            <span className="kyc-region-mark">{va.provider === 'monnify' ? 'M' : 'P'}</span>
            <div className="grow">
              <strong className="account-number">{va.account_number}</strong>
              <span className="muted">
                {va.bank_name} · {va.account_name}
              </span>
            </div>
            <Badge tone="success">Active</Badge>
          </div>
          <div className="kyc-success-steps">
            <div className="kyc-success-step done">
              <span className="kyc-success-step-icon">
                <CheckIcon size={16} />
              </span>
              <div className="grow">
                <span className="eyebrow">Step 1</span>
                <h3>Identity &amp; Face Check</h3>
                <p className="muted">Identity and liveness confirmed</p>
              </div>
              <Badge tone="success">Done</Badge>
            </div>
            <div className="kyc-success-step done">
              <span className="kyc-success-step-icon">
                <CheckIcon size={16} />
              </span>
              <div className="grow">
                <span className="eyebrow">Step 2</span>
                <h3>Salary Account</h3>
                <p className="muted">Reserved account active</p>
              </div>
              <Badge tone="success">Done</Badge>
            </div>
            <div className="kyc-success-step">
              <span className="kyc-success-step-icon">3</span>
              <div className="grow">
                <span className="eyebrow">Step 3</span>
                <h3>Setup Checklist</h3>
                <p className="muted">Income, vaults &amp; rules</p>
              </div>
              <Badge tone="info">Next</Badge>
            </div>
          </div>
          <div className="kyc-success-actions">
            <Link to="/dashboard" className="btn btn-secondary">
              Go to Dashboard
            </Link>
            <Link to="/onboarding" className="btn btn-primary">
              Continue to Setup Checklist
            </Link>
          </div>
        </div>
      </>
    )
  }

  if (inReview) {
    return (
      <>
        {header}
        {alerts}
        <div className="card kyc-result">
          <div className="kyc-result-icon warning" aria-hidden="true">
            <ClockIcon />
          </div>
          <span className="eyebrow">Verification in review</span>
          <h2>We are checking your face check</h2>
          <p>Your face check was submitted. This can take a few minutes. Check again shortly.</p>
          <div className="kyc-result-meta">
            <div>
              Face check <StatusBadge status={status.liveness_status} />
            </div>
          </div>
          <div className="kyc-result-actions">
            <Button type="button" onClick={checkStatus} loading={refreshing}>
              Check verification status
            </Button>
            <Link to="/dashboard" className="btn btn-secondary">
              Go to Dashboard
            </Link>
          </div>
        </div>
      </>
    )
  }

  if (needsRetry && !retryOpen) {
    return (
      <>
        {header}
        {alerts}
        <div className="card kyc-result">
          <div className="kyc-result-icon danger" aria-hidden="true">
            <AlertIcon />
          </div>
          <span className="eyebrow">Action needed</span>
          <h2>{copy.title}</h2>
          <p>{copy.body}</p>
          <div className="kyc-result-meta">
            <div>
              Identity check <StatusBadge status={status.id_check_status} />
            </div>
            <div>
              Face check <StatusBadge status={status.liveness_status} />
            </div>
          </div>
          <div className="kyc-result-actions">
            <Button type="button" onClick={startRetry}>
              Try again
            </Button>
            <Link to="/dashboard" className="btn btn-secondary">
              Go to Dashboard
            </Link>
          </div>
        </div>
      </>
    )
  }

  if (!status.email_verified) {
    return (
      <>
        {header}
        {alerts}
        <div className="card kyc-gate">
          <div className="kyc-gate-icon" aria-hidden="true">
            <ShieldIcon size={27} />
          </div>
          <span className="eyebrow">Email required</span>
          <h2>Verify your email first</h2>
          <p>
            We sent a 6-digit code to <strong>{user?.email}</strong>. Verify it to start identity verification.
          </p>
          <Link to="/verify" state={{ email: user?.email }} className="btn btn-primary">
            Verify email
          </Link>
        </div>
      </>
    )
  }

  return (
    <>
      {header}
      {alerts}
      <div className="kyc-layout">
        <div className="card kyc-wizard">
          <div className="kyc-progress" role="list" aria-label="Verification steps">
            {STEPS.map((item) => {
              const state = item.step < step ? 'done' : item.step === step ? 'active' : ''
              return (
                <div
                  key={item.step}
                  className={`kyc-progress-step ${state}`}
                  role="listitem"
                  aria-current={state === 'active' ? 'step' : undefined}
                >
                  <span className="kyc-progress-track" />
                  <span className="kyc-progress-label">
                    <span className="kyc-progress-dot">
                      {state === 'done' ? <CheckIcon size={12} /> : item.step}
                    </span>
                    {item.label}
                  </span>
                </div>
              )
            })}
          </div>

          {step === 1 ? (
            <>
              <div className="kyc-step-head">
                <span className="eyebrow">Step 1 of 3</span>
                <h2>Profile Basics</h2>
                <p>
                  Confirm your mobile number and country of residence. We use these details for account updates and
                  verification.
                </p>
              </div>
              <form className="kyc-form" onSubmit={saveProfile}>
                <Field label="Mobile phone number" hint="We use this number for account updates only.">
                  <div className="kyc-phone-field">
                    <span className="kyc-phone-prefix">+234</span>
                    <Input
                      id="kyc-phone"
                      type="tel"
                      inputMode="numeric"
                      autoComplete="tel-national"
                      placeholder="803 456 7890"
                      value={formatPhone(phoneDigits)}
                      onChange={(e) => {
                        setPhoneDigits(cleanPhoneInput(e.target.value))
                        if (error) setError('')
                      }}
                    />
                  </div>
                </Field>
                <Field label="Residence country" hint="Identity verification is available in Nigeria only.">
                  <Select id="kyc-country" className="kyc-select" value="NG" onChange={() => undefined}>
                    <option value="NG">Nigeria</option>
                  </Select>
                </Field>
                <div className="kyc-actions kyc-actions-end">
                  <Button type="submit" className="kyc-primary" loading={savingProfile}>
                    Save and Continue
                  </Button>
                </div>
              </form>
            </>
          ) : null}

          {step === 2 ? (
            <>
              <div className="kyc-step-head">
                <span className="eyebrow">Step 2 of 3</span>
                <h2>Identity Check</h2>
                <p>
                  Choose BVN or NIN and enter your 11-digit number. We check it with our identity provider before the
                  face check.
                </p>
              </div>
              <form className="kyc-form" onSubmit={verifyIdentity}>
                <Field label="Identity type" hint="Use the identity number linked to your bank records.">
                  <Select
                    id="kyc-id-type"
                    className="kyc-select"
                    value={idType}
                    onChange={(e) => {
                      setIdType(e.target.value as IdType)
                      setIdNumber('')
                      if (error) setError('')
                    }}
                  >
                    <option value="bvn">BVN — Bank Verification Number</option>
                    <option value="nin">NIN — National Identification Number</option>
                  </Select>
                </Field>
                <Field
                  label={`${idType === 'bvn' ? 'BVN' : 'NIN'} number`}
                  hint="We send this to our identity provider only. We store the last 4 digits, not the full number."
                >
                  <Input
                    id="kyc-id-number"
                    type="text"
                    inputMode="numeric"
                    autoComplete="off"
                    placeholder={idType === 'bvn' ? testBvn : testNin}
                    value={idNumber}
                    onChange={(e) => {
                      setIdNumber(e.target.value.replace(/\D/g, '').slice(0, 11))
                      if (error) setError('')
                    }}
                  />
                </Field>
                {status.sandbox_mode ? (
                  <Alert tone="info">
                    Sandbox test {idType === 'bvn' ? 'BVN' : 'NIN'}:{' '}
                    <strong>{idType === 'bvn' ? testBvn : testNin}</strong>
                  </Alert>
                ) : null}
                <div className="kyc-id-note">
                  <IdIcon size={19} />
                  <div>
                    <strong>What happens next</strong>
                    <p>
                      After the identity check passes, you complete a quick face check on a secure page. Your status
                      becomes approved only after both checks pass.
                    </p>
                  </div>
                </div>
                <div className="kyc-actions">
                  <Button type="button" variant="secondary" onClick={() => goToStep(1)}>
                    Back
                  </Button>
                  <Button
                    type="submit"
                    className="kyc-primary"
                    loading={verifyingId}
                    disabled={idNumber.length !== 11 || !profileReady}
                  >
                    Verify identity
                  </Button>
                </div>
              </form>
            </>
          ) : null}

          {step === 3 ? (
            <div className="kyc-handoff">
              <div className="kyc-face-ring" aria-hidden="true">
                <FaceIcon size={64} />
              </div>
              <span className="eyebrow">Step 3 of 3</span>
              <h2>Face Check</h2>
              <p>
                Open the secure verification page and complete a quick liveness check. Use a well-lit place and look
                directly at the camera.
              </p>
              <div className="kyc-handoff-tags">
                <span className="kyc-tag">
                  <FaceIcon size={14} /> Liveness check
                </span>
                <span className="kyc-tag">Secure session</span>
              </div>
              {hostedUrl ? (
                <div className="kyc-handoff-actions">
                  <a href={hostedUrl} className="btn btn-primary kyc-open-btn">
                    Open secure verification page
                    <ExternalIcon />
                  </a>
                  <Button type="button" variant="secondary" onClick={checkStatus} loading={refreshing}>
                    Check verification status
                  </Button>
                </div>
              ) : (
                <div className="kyc-handoff-actions">
                  <Button type="button" className="kyc-primary" onClick={initiate} loading={busy}>
                    Start face check
                  </Button>
                </div>
              )}
              <p className="kyc-handoff-hint">
                The secure page opens in this tab. After the face check, return here and your result will load
                automatically.
              </p>
              <button type="button" className="kyc-text-btn" onClick={() => goToStep(2)}>
                Use a different identity number
              </button>
            </div>
          ) : null}
        </div>

        <aside className="stack gap">
          <Card title="Verification summary">
            <div className="kyc-summary-list">
              <div className="kyc-summary-row">
                <span className={`kyc-summary-icon ${profileReady ? 'done' : ''}`}>
                  {profileReady ? <CheckIcon size={15} /> : <IdIcon size={16} />}
                </span>
                <div className="grow">
                  <strong>Profile basics</strong>
                  <span className="muted">Phone and country</span>
                </div>
                {profileReady ? <Badge tone="success">Complete</Badge> : <Badge tone="warning">Action needed</Badge>}
              </div>
              <div className="kyc-summary-row">
                <span className={`kyc-summary-icon ${status.id_check_status === 'passed' ? 'done' : ''}`}>
                  <IdIcon size={16} />
                </span>
                <div className="grow">
                  <strong>Identity check</strong>
                  <span className="muted">BVN or NIN</span>
                </div>
                <StatusBadge status={status.id_check_status} />
              </div>
              <div className="kyc-summary-row">
                <span className={`kyc-summary-icon ${status.liveness_status === 'passed' ? 'done' : ''}`}>
                  <FaceIcon size={17} />
                </span>
                <div className="grow">
                  <strong>Face check</strong>
                  <span className="muted">Liveness</span>
                </div>
                <StatusBadge status={status.liveness_status} />
              </div>
              <div className="kyc-summary-row">
                <span className="kyc-summary-icon">
                  <IdIcon size={16} />
                </span>
                <div className="grow">
                  <strong>Salary account</strong>
                  <span className="muted">BVN or NIN needed</span>
                </div>
                <Badge tone="info">After approval</Badge>
              </div>
            </div>
          </Card>
          <div className="kyc-safe-note">
            <ShieldIcon size={20} />
            <div>
              <strong>Your data is protected</strong>
              <p>
                We check your BVN or NIN with our identity provider, then run the face check on a secure page. We store
                only the last 4 digits of your identity number. After approval, you enter BVN or NIN again to create
                your salary account, and we never store or log the full number.
              </p>
            </div>
          </div>
        </aside>
      </div>
    </>
  )
}

function CheckIcon({ size = 16 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M20 6 9 17l-5-5" />
    </svg>
  )
}

function IdIcon({ size = 18 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <rect x="3" y="5" width="18" height="14" rx="3" />
      <circle cx="8.5" cy="11" r="1.7" />
      <path d="M5.8 15.4c.5-1 1.5-1.5 2.7-1.5s2.2.5 2.7 1.5" />
      <path d="M14 10h4" />
      <path d="M14 13.5h3" />
    </svg>
  )
}

function FaceIcon({ size = 24 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <circle cx="12" cy="9" r="3.4" />
      <path d="M5.2 20c1.1-3.1 3.6-4.8 6.8-4.8s5.7 1.7 6.8 4.8" />
    </svg>
  )
}

function ShieldIcon({ size = 20 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M12 3 5 6v5.4c0 4.3 2.8 7.4 7 9.6 4.2-2.2 7-5.3 7-9.6V6l-7-3Z" />
      <path d="m9 12 2.2 2.2L15 10.4" />
    </svg>
  )
}

function ClockIcon() {
  return (
    <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7v5l3.2 2" />
    </svg>
  )
}

function AlertIcon() {
  return (
    <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M12 4 3.5 19h17L12 4Z" />
      <path d="M12 10v4" />
      <circle cx="12" cy="16.5" r="0.5" fill="currentColor" />
    </svg>
  )
}

function ExternalIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M14 5h5v5" />
      <path d="M19 5 10 14" />
      <path d="M19 13v5a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1h5" />
    </svg>
  )
}
