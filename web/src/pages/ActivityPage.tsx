import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { SplitRun, SplitRunSummary, Transaction } from '../types'
import {
  Alert,
  Button,
  Card,
  Empty,
  Loading,
  PageHeader,
  Select,
  StatusBadge,
  formatDate,
  formatDateTime,
  koboToNaira,
  titleCase,
} from '../ui'

type Tab = 'transactions' | 'runs'
type DownloadKey = 'csv' | 'pdf' | 'receipt' | null

function triggerDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export function ActivityPage() {
  const [params, setParams] = useSearchParams()
  const [tab, setTab] = useState<Tab>('transactions')
  const [transactions, setTransactions] = useState<Transaction[]>([])
  const [runs, setRuns] = useState<SplitRunSummary[]>([])
  const [selectedRun, setSelectedRun] = useState<SplitRun | null>(null)
  const [selectedTx, setSelectedTx] = useState<Transaction | null>(null)
  const [type, setType] = useState('')
  const [status, setStatus] = useState('')
  const [loading, setLoading] = useState(true)
  const [downloading, setDownloading] = useState<DownloadKey>(null)
  const [error, setError] = useState('')
  const [actionError, setActionError] = useState('')

  async function refresh() {
    try {
      const [txRes, runsRes] = await Promise.all([api.transactions({ limit: 100 }), api.splitHistory()])
      setTransactions(txRes.transactions)
      setRuns(runsRes.runs)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load activity.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useLiveEvent((event) => {
    void refresh()
    const runId = selectedRun?.id
    if (runId && (event.payload as { run_id?: string }).run_id === runId) {
      void api
        .splitRun(runId)
        .then((res) => setSelectedRun(res.run))
        .catch(() => undefined)
    }
  }, 'money.updated')

  useEffect(() => {
    const runId = params.get('run')
    if (!runId) {
      setSelectedRun(null)
      return
    }
    api
      .splitRun(runId)
      .then((res) => setSelectedRun(res.run))
      .catch(() => setSelectedRun(null))
  }, [params])

  async function openRun(run: SplitRunSummary) {
    try {
      const res = await api.splitRun(run.id)
      setSelectedRun(res.run)
      const next = new URLSearchParams(params)
      next.set('run', run.id)
      setParams(next)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the split run.')
    }
  }

  function closeRun() {
    const next = new URLSearchParams(params)
    next.delete('run')
    setParams(next)
    setSelectedRun(null)
  }

  async function exportStatement(format: 'csv' | 'pdf') {
    setActionError('')
    setDownloading(format)
    try {
      const blob = await api.exportStatement(format)
      triggerDownload(blob, `paysplit-statement-${new Date().toISOString().slice(0, 10)}.${format}`)
    } catch (err) {
      setActionError(err instanceof Error ? err.message : 'Could not export the statement.')
    } finally {
      setDownloading(null)
    }
  }

  async function downloadReceipt(tx: Transaction) {
    setActionError('')
    setDownloading('receipt')
    try {
      const blob = await api.receipt(tx.id)
      triggerDownload(blob, `paysplit-receipt-${tx.id.slice(0, 8)}.pdf`)
    } catch (err) {
      setActionError(err instanceof Error ? err.message : 'Could not download the receipt.')
    } finally {
      setDownloading(null)
    }
  }

  if (loading) return <Loading label="Loading activity…" />

  const filteredTx = transactions.filter(
    (tx) => (!type || tx.type === type) && (!status || tx.status === status),
  )
  const txTypes = [...new Set(transactions.map((tx) => tx.type))].sort()

  return (
    <>
      <PageHeader
        eyebrow="Records"
        title="Activity"
        description="Every salary credit, allocation, transfer and wallet movement."
        action={
          <>
            <Button
              variant="secondary"
              loading={downloading === 'csv'}
              disabled={downloading !== null && downloading !== 'csv'}
              onClick={() => exportStatement('csv')}
            >
              Statement CSV
            </Button>
            <Button
              variant="secondary"
              loading={downloading === 'pdf'}
              disabled={downloading !== null && downloading !== 'pdf'}
              onClick={() => exportStatement('pdf')}
            >
              Statement PDF
            </Button>
          </>
        }
      />
      {error ? <Alert tone="danger">{error}</Alert> : null}
      {actionError ? <Alert tone="danger">{actionError}</Alert> : null}

      <div className="tabs">
        <button className={tab === 'transactions' ? 'active' : ''} onClick={() => setTab('transactions')}>
          Transactions
        </button>
        <button className={tab === 'runs' ? 'active' : ''} onClick={() => setTab('runs')}>
          Split runs
        </button>
      </div>

      {tab === 'transactions' ? (
        <Card
          title="Transactions"
          action={
            <div className="filter-row">
              <Select value={type} onChange={(e) => setType(e.target.value)}>
                <option value="">All types</option>
                {txTypes.map((item) => (
                  <option key={item} value={item}>
                    {titleCase(item)}
                  </option>
                ))}
              </Select>
              <Select value={status} onChange={(e) => setStatus(e.target.value)}>
                <option value="">All statuses</option>
                <option value="success">Success</option>
                <option value="pending">Pending</option>
                <option value="failed">Failed</option>
                <option value="skipped">Skipped</option>
              </Select>
            </div>
          }
        >
          {filteredTx.length === 0 ? (
            <Empty title="No matching transactions" message="Try a different filter or wait for your first payday." />
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Type</th>
                    <th>Details</th>
                    <th>Status</th>
                    <th className="right">Amount</th>
                    <th className="right">Date</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredTx.map((tx) => (
                    <tr key={tx.id} className="clickable" onClick={() => setSelectedTx(tx)}>
                      <td>{titleCase(tx.type)}</td>
                      <td>
                        <div>{tx.memo || tx.reference || '—'}</div>
                        <div className="muted tiny mono">{tx.reference}</div>
                      </td>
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
      ) : (
        <Card title="Split runs">
          {runs.length === 0 ? (
            <Empty title="No split runs yet" message="Run a split manually or wait for automatic salary processing." />
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Run</th>
                    <th>Status</th>
                    <th className="right">Salary</th>
                    <th className="right">Allocated</th>
                    <th className="right">Remainder</th>
                    <th className="right">Date</th>
                  </tr>
                </thead>
                <tbody>
                  {runs.map((run) => (
                    <tr key={run.id} className="clickable" onClick={() => openRun(run)}>
                      <td className="mono">{run.id.slice(0, 8)}</td>
                      <td><StatusBadge status={run.status} /></td>
                      <td className="right">{koboToNaira(run.total_kobo)}</td>
                      <td className="right strong">{koboToNaira(run.allocated_kobo)}</td>
                      <td className="right muted">{koboToNaira(run.remainder_kobo)}</td>
                      <td className="right muted">{formatDate(run.created_at)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      )}

      {selectedRun ? (
        <div className="modal-backdrop" onMouseDown={closeRun}>
          <div className="modal wide" onMouseDown={(e) => e.stopPropagation()}>
            <div className="modal-head">
              <div>
                <div className="eyebrow">Split run</div>
                <h2>{formatDateTime(selectedRun.created_at)}</h2>
              </div>
              <button className="icon-btn" onClick={closeRun} aria-label="Close">
                ×
              </button>
            </div>
            <div className="detail-grid">
              <div>
                <span className="muted">Status</span>
                <StatusBadge status={selectedRun.status} />
              </div>
              <div>
                <span className="muted">Salary</span>
                <strong>{koboToNaira(selectedRun.total_kobo)}</strong>
              </div>
              <div>
                <span className="muted">Allocated</span>
                <strong>{koboToNaira(selectedRun.allocated_kobo)}</strong>
              </div>
              <div>
                <span className="muted">Remainder</span>
                <strong>{koboToNaira(selectedRun.remainder_kobo)}</strong>
              </div>
            </div>
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Rule</th>
                    <th>Destination</th>
                    <th>Status</th>
                    <th className="right">Requested</th>
                    <th className="right">Allocated</th>
                  </tr>
                </thead>
                <tbody>
                  {selectedRun.allocations.map((allocation) => (
                    <tr key={allocation.id}>
                      <td>{allocation.name || '—'}</td>
                      <td>{titleCase(allocation.destination)}</td>
                      <td>
                        <StatusBadge status={allocation.status} />
                        {allocation.skip_reason ? (
                          <div className="muted tiny">{titleCase(allocation.skip_reason)}</div>
                        ) : null}
                      </td>
                      <td className="right muted">{koboToNaira(allocation.requested_kobo)}</td>
                      <td className="right strong">{koboToNaira(allocation.amount_kobo)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      ) : null}

      {selectedTx ? (
        <div className="modal-backdrop" onMouseDown={() => setSelectedTx(null)}>
          <div className="modal" onMouseDown={(e) => e.stopPropagation()}>
            <div className="modal-head">
              <div>
                <div className="eyebrow">Transaction</div>
                <h2>{titleCase(selectedTx.type)}</h2>
              </div>
              <button className="icon-btn" onClick={() => setSelectedTx(null)} aria-label="Close">
                ×
              </button>
            </div>
            <div className="detail-grid">
              <div>
                <span className="muted">Amount</span>
                <strong>{koboToNaira(selectedTx.amount_kobo)}</strong>
              </div>
              <div>
                <span className="muted">Status</span>
                <StatusBadge status={selectedTx.status} />
              </div>
              <div>
                <span className="muted">Date</span>
                <span>{formatDateTime(selectedTx.created_at)}</span>
              </div>
              <div>
                <span className="muted">Reference</span>
                <span className="mono break">{selectedTx.reference || '—'}</span>
              </div>
            </div>
            <p className="muted">{selectedTx.memo || 'No memo provided.'}</p>
            <div className="modal-actions">
              <Button
                variant="secondary"
                loading={downloading === 'receipt'}
                disabled={selectedTx.status !== 'success' || (downloading !== null && downloading !== 'receipt')}
                onClick={() => downloadReceipt(selectedTx)}
              >
                {selectedTx.status === 'success' ? 'Download receipt' : 'Receipt unavailable'}
              </Button>
              <Button variant="ghost" onClick={() => setSelectedTx(null)}>
                Close
              </Button>
            </div>
          </div>
        </div>
      ) : null}
    </>
  )
}
