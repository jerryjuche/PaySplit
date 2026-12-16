import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { useAuth } from '../auth'
import type { KYCStatus } from '../types'
import {
  Alert,
  Badge,
  Button,
  Card,
  Field,
  Loading,
  PageHeader,
  Select,
  StatusBadge,
  formatDateTime,
  titleCase,
} from '../ui'

export function KYCPage() {
  const { refreshUser } = useAuth()
  const [status, setStatus] = useState<KYCStatus | null>(null)
  const [idType, setIdType] = useState<'bvn' | 'nin'>('bvn')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [refreshing, setRefreshing] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [hostedUrl, setHostedUrl] = useState('')

  async function load() {
    try {
      const res = await api.kycStatus()
      setStatus(res)
      setHostedUrl(res.hosted_url || '')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load KYC status.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  async function initiate() {
    setError('')
    setNotice('')
    setBusy(true)
    try {
      const res = await api.initiateKYC(idType)
      setHostedUrl(res.hosted_url)
      setNotice('Verification session started. Complete it in the hosted Dojah page, then refresh the result here.')
      if (res.hosted_url) window.open(res.hosted_url, '_blank', 'noopener,noreferrer')
      await load()
      await refreshUser()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not start identity verification.')
    } finally {
      setBusy(false)
    }
  }

  async function refresh() {
    setError('')
    setNotice('')
    setRefreshing(true)
    try {
      const res = await api.refreshKYC()
      setNotice(`Provider result refreshed. KYC status: ${titleCase(String(res.kyc_status ?? 'unknown'))}.`)
      await load()
      await refreshUser()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not refresh the verification result.')
    } finally {
      setRefreshing(false)
    }
  }

  if (loading) return <Loading label="Loading identity status…" />
  if (!status) {
    return (
      <>
        <PageHeader title="Identity verification" />
        <Alert tone="danger">{error || 'No KYC status available.'}</Alert>
      </>
    )
  }

  const approved = status.kyc_status === 'verified' || status.kyc_status === 'approved'
  const inProgress =
    status.kyc_status === 'in_progress' || status.kyc_status === 'pending_review' || status.kyc_status === 'pending'
  const testBvn = status.sandbox_test_ids?.bvn ?? '22222222222'
  const testNin = status.sandbox_test_ids?.nin ?? '70123456789'
  const sandboxFailure =
    status.sandbox_mode &&
    (status.id_check_status === 'failed' ||
      status.kyc_status === 'action_required' ||
      status.kyc_status === 'rejected')

  return (
    <>
      <PageHeader
        eyebrow="Identity"
        title="Verify your identity"
        description="PaySplit uses Dojah to confirm your BVN or NIN and a quick liveness check."
        action={<StatusBadge status={status.kyc_status} />}
      />
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error ? <Alert tone="danger">{error}</Alert> : null}
      {status.sandbox_mode ? (
        <Alert tone="warning">
          Dojah sandbox is active. Real BVN and NIN lookups fail in sandbox. Use Test BVN <strong>{testBvn}</strong>{' '}
          or Test NIN <strong>{testNin}</strong> to complete the flow. Live identity verification requires production
          Dojah credentials.
        </Alert>
      ) : null}
      {sandboxFailure ? (
        <Alert tone="warning">
          Dojah sandbox rejected the last ID lookup. Retry with Test BVN <strong>{testBvn}</strong> or Test NIN{' '}
          <strong>{testNin}</strong>.
        </Alert>
      ) : null}
      {!status.profile_complete ? (
        <Alert tone="warning">
          Complete your phone number and country first. <Link to="/onboarding">Open onboarding →</Link>
        </Alert>
      ) : null}
      {!status.email_verified ? (
        <Alert tone="warning">
          Verify your email before starting KYC. <Link to="/verify">Verify email →</Link>
        </Alert>
      ) : null}

      <div className="grid two-one">
        <Card title="Verification status" action={approved ? <Badge tone="success">Approved</Badge> : null}>
          <div className="kyc-status-grid">
            <div>
              <span className="label">Overall</span>
              <StatusBadge status={status.kyc_status} />
            </div>
            <div>
              <span className="label">ID document</span>
              <StatusBadge status={status.id_check_status} />
            </div>
            <div>
              <span className="label">Liveness</span>
              <StatusBadge status={status.liveness_status} />
            </div>
            <div>
              <span className="label">Provider</span>
              <strong className="capitalize">{status.provider || 'Dojah'}</strong>
            </div>
          </div>

          <div className="detail-list">
            <Info label="ID type" value={status.id_type ? status.id_type.toUpperCase() : 'Not selected'} />
            <Info label="Reference" value={status.widget_ref || '—'} mono />
            <Info
              label="Provider status"
              value={status.provider_reference ? 'Session linked' : 'No provider session'}
            />
            <Info
              label="Widget configured"
              value={status.widget_id_configured ? 'Yes' : 'No — contact the operator'}
            />
            <Info label="Environment" value={status.sandbox_mode ? 'Dojah sandbox' : 'Dojah production'} />
          </div>

          {!approved ? (
            <div className="kyc-start">
              <Field label="Choose ID type">
                <Select value={idType} onChange={(e) => setIdType(e.target.value as 'bvn' | 'nin')}>
                  <option value="bvn">BVN</option>
                  <option value="nin">NIN</option>
                </Select>
              </Field>
              <div className="row gap">
                <Button onClick={initiate} loading={busy} disabled={!status.profile_complete || !status.email_verified}>
                  {inProgress ? 'Restart verification' : 'Start hosted verification'}
                </Button>
                {hostedUrl ? (
                  <a href={hostedUrl} target="_blank" rel="noreferrer" className="btn btn-secondary">
                    Open hosted page
                  </a>
                ) : null}
              </div>
            </div>
          ) : (
            <div className="approved-panel">
              <div className="approved-mark">✓</div>
              <div>
                <strong>Identity approved</strong>
                <p className="muted">You can now create your salary account and activate split rules.</p>
                <Link to="/onboarding" className="text-link">
                  Create salary account →
                </Link>
              </div>
            </div>
          )}
        </Card>

        <div className="stack gap">
          <Card title="After verifying">
            <p className="muted">
              Dojah may take a moment to return the final result. Use refresh below after completing the hosted flow.
            </p>
            <Button variant="secondary" onClick={refresh} loading={refreshing} className="btn-block">
              Refresh provider result
            </Button>
          </Card>
          <Card title={status.sandbox_mode ? 'Dojah sandbox' : 'Provider environment'}>
            {status.sandbox_mode ? (
              <>
                <p className="muted small">
                  Real identity numbers cannot be validated in Dojah sandbox. Use these test values instead:
                </p>
                <div className="detail-list">
                  <Info label="Test BVN" value={testBvn} mono />
                  <Info label="Test NIN" value={testNin} mono />
                </div>
              </>
            ) : (
              <p className="muted small">
                Dojah production lookups are enabled. Use the identity number that belongs to you.
              </p>
            )}
            {status.sandbox_tools_enabled ? <Badge tone="warning">Sandbox tools on</Badge> : null}
          </Card>
          <Card title="Timeline">
            <div className="muted small">
              Session created{' '}
              {status.widget_ref ? 'and linked to your account' : 'not started'}. Overall status:{' '}
              {titleCase(status.kyc_status)}.
            </div>
            {hostedUrl ? (
              <a href={hostedUrl} target="_blank" rel="noreferrer" className="text-link">
                Hosted verification link →
              </a>
            ) : null}
            <div className="muted small">Last checked {formatDateTime(new Date().toISOString())}</div>
          </Card>
        </div>
      </div>
    </>
  )
}

function Info({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div>
      <span className="muted">{label}</span>
      <span className={mono ? 'mono break' : ''}>{value}</span>
    </div>
  )
}
