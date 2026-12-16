import { useEffect, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { Dashboard } from '../types'
import {
  Alert,
  Badge,
  Button,
  Card,
  Empty,
  Loading,
  PageHeader,
  Stat,
  StatusBadge,
  formatDate,
  formatDateTime,
  koboToNaira,
  titleCase,
} from '../ui'

const nextSteps: Record<string, { title: string; body: string; cta: string; to: string }> = {
  verify_email: {
    title: 'Verify your email',
    body: 'Confirm your email address to unlock profile changes, rules and transfers.',
    cta: 'Verify email',
    to: '/verify',
  },
  complete_profile: {
    title: 'Complete your profile',
    body: 'Add your phone number and country so PaySplit can start identity verification.',
    cta: 'Complete profile',
    to: '/kyc',
  },
  verify_identity: {
    title: 'Verify your identity',
    body: 'Complete your BVN or NIN check, then the face check, before receiving salary.',
    cta: 'Start verification',
    to: '/kyc',
  },
  create_salary_account: {
    title: 'Create your salary account',
    body: 'Get a dedicated account number that receives your salary automatically.',
    cta: 'Create account',
    to: '/onboarding',
  },
  create_split_rules: {
    title: 'Plan your first split',
    body: 'Tell PaySplit where each part of your salary should go on payday.',
    cta: 'Create split rules',
    to: '/rules',
  },
}

export function DashboardPage() {
  const [data, setData] = useState<Dashboard | null>(null)
  const [error, setError] = useState('')
  const [copied, setCopied] = useState(false)
  const navigate = useNavigate()
  const location = useLocation()
  const notice = (location.state as { notice?: string } | null)?.notice

  async function refresh() {
    try {
      const res = await api.dashboard()
      setData(res.dashboard)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load your dashboard.')
    }
  }

  useEffect(() => {
    void refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useLiveEvent(() => {
    void refresh()
  })

  async function copyAccount() {
    if (!data?.virtual_account) return
    await navigator.clipboard.writeText(data.virtual_account.account_number)
    setCopied(true)
    window.setTimeout(() => setCopied(false), 1800)
  }

  if (error) {
    return (
      <>
        <PageHeader title="Overview" />
        <Alert tone="danger">{error}</Alert>
      </>
    )
  }
  if (!data) return <Loading label="Loading your overview…" />

  const step = nextSteps[data.next_step]
  const firstName = data.virtual_account?.account_name?.split(' ')[0] ?? ''

  return (
    <>
      <PageHeader
        eyebrow="Overview"
        title={firstName ? `Hello, ${firstName}` : 'Your money at a glance'}
        description="Salary, wallets and split activity in one place."
        action={
          <Button variant="secondary" onClick={() => navigate('/activity')}>
            View activity
          </Button>
        }
      />

      {notice ? <Alert tone="success">{notice}</Alert> : null}

      {step ? (
        <div className="next-step">
          <div>
            <div className="eyebrow">Next step</div>
            <h3>{step.title}</h3>
            <p>{step.body}</p>
          </div>
          <Link to={step.to} className="next-step-link">
            {step.cta} →
          </Link>
        </div>
      ) : data.salary_awaited ? (
        <Alert tone="warning">
          Your expected payday has passed and no salary has landed this month. Share your salary account with your
          employer.
        </Alert>
      ) : null}

      <div className="stats-grid">
        <Stat
          label="Available to split"
          value={koboToNaira(data.salary_balance_kobo)}
          note={data.salary_balance_kobo > 0 ? 'Salary waiting for a split' : 'No unsplit salary'}
          tone="accent"
        />
        <Stat label="Wallet savings" value={koboToNaira(data.total_wallet_kobo)} note="Across all wallets" />
        <Stat label="Salary received" value={koboToNaira(data.total_salary_received_kobo)} note="All time" />
        <Stat label="Allocated" value={koboToNaira(data.total_allocated_kobo)} note="All splits" />
      </div>

      <div className="grid two-one">
        <Card
          title="Salary account"
          action={data.virtual_account ? <StatusBadge status={data.virtual_account.status} /> : null}
        >
          {data.virtual_account ? (
            <div className="salary-account">
              <div>
                <span className="label">Account number</span>
                <div className="account-number">{data.virtual_account.account_number}</div>
                <span className="muted">
                  {data.virtual_account.bank_name} · {data.virtual_account.account_name}
                </span>
              </div>
              <Button variant="secondary" onClick={copyAccount}>
                {copied ? 'Copied' : 'Copy number'}
              </Button>
            </div>
          ) : (
            <Empty
              title="No salary account yet"
              message="Create an account number after identity verification."
              action={
                <Link className="text-link" to="/onboarding">
                  Go to onboarding →
                </Link>
              }
            />
          )}
          <div className="inline-meta">
            <div>
              <span className="label">KYC status</span>
              <StatusBadge status={data.kyc_status} />
            </div>
            <div>
              <span className="label">Email</span>
              <StatusBadge status={data.email_verified ? 'verified' : 'pending'} />
            </div>
            <div>
              <span className="label">Next salary</span>
              <strong>{data.next_salary_expected ? formatDate(data.next_salary_date) : 'Not scheduled'}</strong>
            </div>
          </div>
        </Card>

        <Card
          title="Ready to split?"
          action={data.run_now_available ? <Badge tone="success">Available</Badge> : null}
        >
          <div className="run-now-panel">
            <p className="muted">
              {data.run_now_available
                ? 'There is salary available and your active rules are ready.'
                : 'You need verified KYC, a salary balance and at least one active rule.'}
            </p>
            <div className="run-now-total">{koboToNaira(data.salary_balance_kobo)}</div>
            <div className="row gap">
              <Link to="/rules" className="btn btn-primary">
                Review rules
              </Link>
              <Link to="/activity" className="btn btn-ghost">
                Split history
              </Link>
            </div>
          </div>
        </Card>
      </div>

      <div className="grid two-one">
        <Card title="Wallets" action={<Link className="text-link" to="/wallets">Manage →</Link>}>
          {data.wallets.length === 0 ? (
            <Empty
              title="No wallets yet"
              message="Wallets hold money for a goal, like rent or an emergency fund."
              action={<Link className="text-link" to="/wallets">Create a wallet →</Link>}
            />
          ) : (
            <div className="wallet-list">
              {data.wallets.slice(0, 4).map((wallet) => (
                <div className="wallet-row" key={wallet.id}>
                  <div className="wallet-icon">{wallet.name.slice(0, 1).toUpperCase()}</div>
                  <div className="grow">
                    <strong>{wallet.name}</strong>
                    <span className="muted">{titleCase(wallet.category)}</span>
                  </div>
                  <div className="right">
                    <strong>{koboToNaira(wallet.balance_kobo)}</strong>
                    {wallet.target_amount_kobo > 0 ? (
                      <span className="muted">
                        of {koboToNaira(wallet.target_amount_kobo)}
                      </span>
                    ) : null}
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card title="Recent runs" action={<Link className="text-link" to="/activity">All runs →</Link>}>
          {data.recent_runs.length === 0 ? (
            <Empty title="No splits yet" message="Your first split will appear here after payday." />
          ) : (
            <div className="timeline">
              {data.recent_runs.slice(0, 4).map((run) => (
                <Link to={`/activity?run=${run.id}`} className="timeline-item" key={run.id}>
                  <span className={`timeline-dot tone-${run.status}`} />
                  <div className="grow">
                    <strong>{koboToNaira(run.allocated_kobo)} allocated</strong>
                    <span className="muted">{formatDateTime(run.created_at)}</span>
                  </div>
                  <StatusBadge status={run.status} />
                </Link>
              ))}
            </div>
          )}
        </Card>
      </div>

      <Card title="Recent transactions" action={<Link className="text-link" to="/activity">See all →</Link>}>
        {data.recent_transactions.length === 0 ? (
          <Empty title="No movements yet" message="Salary credits, splits and transfers appear here." />
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Type</th>
                  <th>Reference</th>
                  <th>Status</th>
                  <th className="right">Amount</th>
                  <th className="right">Date</th>
                </tr>
              </thead>
              <tbody>
                {data.recent_transactions.map((tx) => (
                  <tr key={tx.id}>
                    <td>{titleCase(tx.type)}</td>
                    <td className="mono small">{tx.reference || tx.memo || '—'}</td>
                    <td><StatusBadge status={tx.status} /></td>
                    <td className="right strong">{koboToNaira(tx.amount_kobo)}</td>
                    <td className="right muted">{formatDate(tx.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </>
  )
}
