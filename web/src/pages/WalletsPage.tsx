import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { Transaction, Wallet } from '../types'
import { koboToNaira, nairaToKobo, titleCase } from '../ui'
import {
  AdminBreadcrumb,
  FilterTabs,
  Pagination,
  Pill,
  SearchBox,
  WalletGlyph,
  dateTimeRows,
  txStatusLabel,
  walletTone,
} from '../components/adminUi'
import { IconChevronRight, IconClose, IconSearch, IconTransfer } from '../components/AdminIcons'
import { CountUp } from '../components/CountUp'

const categories = ['Savings', 'Rent', 'Utilities', 'Education', 'Emergency', 'Family', 'Personal', 'Other']
const emptyForm = { name: '', category: 'Savings', target: '', description: '' }

export function WalletsPage() {
  const [wallets, setWallets] = useState<Wallet[]>([])
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [activity, setActivity] = useState<Transaction[]>([])
  const [allActivity, setAllActivity] = useState<Transaction[]>([])
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [sheet, setSheet] = useState<'add' | 'edit' | null>(null)
  const [form, setForm] = useState(emptyForm)
  const [amount, setAmount] = useState('')
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState('all')
  const [page, setPage] = useState(1)

  const selected = wallets.find((wallet) => wallet.id === selectedId) ?? null
  const totalKobo = wallets.reduce((sum, wallet) => sum + wallet.balance_kobo, 0)

  async function load() {
    try {
      const res = await api.wallets()
      setWallets(res.wallets)
      setSelectedId((current) => (current && res.wallets.some((w) => w.id === current) ? current : null))
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load wallets.')
    } finally {
      setLoading(false)
    }
  }

  async function loadAllActivity() {
    try {
      const res = await api.transactions({ limit: 100 })
      setAllActivity(res.transactions.filter((tx) => tx.wallet_id || tx.type === 'save' || tx.type === 'split'))
    } catch {
      setAllActivity([])
    }
  }

  useEffect(() => {
    void load()
    void loadAllActivity()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    if (!selectedId) {
      setActivity([])
      return
    }
    let active = true
    api
      .walletActivity(selectedId)
      .then((res) => {
        if (active) setActivity(res.transactions)
      })
      .catch(() => {
        if (active) setActivity([])
      })
    return () => {
      active = false
    }
  }, [selectedId])

  useLiveEvent(() => {
    void load()
    void loadAllActivity()
    if (selectedId) {
      void api.walletActivity(selectedId).then((res) => setActivity(res.transactions)).catch(() => undefined)
    }
  }, 'money.updated')

  function openAdd() {
    setForm(emptyForm)
    setError('')
    setNotice('')
    setSheet('add')
  }

  function openEdit(wallet: Wallet) {
    setForm({
      name: wallet.name,
      category: wallet.category,
      target: wallet.target_amount_kobo ? String(wallet.target_amount_kobo / 100) : '',
      description: wallet.description ?? '',
    })
    setError('')
    setNotice('')
    setSheet('edit')
  }

  function closeSheet() {
    setSheet(null)
    setForm(emptyForm)
    setError('')
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    if (!form.name.trim()) {
      setError('Enter a wallet name.')
      return
    }
    setBusy(true)
    try {
      if (sheet === 'edit' && selected) {
        await api.updateWallet(selected.id, {
          name: form.name.trim(),
          category: form.category,
          target_amount_kobo: nairaToKobo(form.target),
          description: form.description.trim(),
        })
        setNotice('Wallet updated.')
      } else {
        const res = await api.createWallet({
          name: form.name.trim(),
          category: form.category,
          target_amount_kobo: nairaToKobo(form.target),
          description: form.description.trim(),
        })
        setNotice('Wallet created.')
        setSelectedId(res.wallet.id)
      }
      closeSheet()
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the wallet.')
    } finally {
      setBusy(false)
    }
  }

  async function move(kind: 'fund' | 'withdraw') {
    if (!selected) return
    const amountKobo = nairaToKobo(amount)
    if (amountKobo <= 0) {
      setError('Enter an amount greater than zero.')
      return
    }
    setError('')
    setNotice('')
    setBusy(true)
    const key = crypto.randomUUID()
    try {
      if (kind === 'fund') await api.fundWallet(selected.id, amountKobo, key)
      else await api.moveWalletToSalary(selected.id, amountKobo, key)
      setNotice(kind === 'fund' ? 'Salary moved into wallet.' : 'Money moved back to your salary account.')
      setAmount('')
      await load()
      if (selectedId) {
        const res = await api.walletActivity(selectedId)
        setActivity(res.transactions)
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not move money.')
    } finally {
      setBusy(false)
    }
  }

  async function remove() {
    if (!selected) return
    if (!window.confirm(`Delete "${selected.name}"? Move any money out first.`)) return
    setError('')
    setNotice('')
    setBusy(true)
    try {
      await api.deleteWallet(selected.id)
      setSelectedId(null)
      setNotice('Wallet deleted.')
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete the wallet.')
    } finally {
      setBusy(false)
    }
  }

  const walletMap = new Map(wallets.map((w) => [w.id, w]))
  const filteredActivity = useMemo(() => {
    const q = search.trim().toLowerCase()
    return allActivity.filter((tx) => {
      if (filter === 'wallet' && !tx.wallet_id) return false
      if (filter === 'beneficiary' && tx.wallet_id) return false
      if (!q) return true
      return [tx.memo, tx.reference, tx.type].join(' ').toLowerCase().includes(q)
    })
  }, [allActivity, search, filter])

  const PAGE = 10
  const pageCount = Math.max(1, Math.ceil(filteredActivity.length / PAGE))
  const safePage = Math.min(page, pageCount)
  const visibleActivity = filteredActivity.slice((safePage - 1) * PAGE, safePage * PAGE)

  useEffect(() => {
    setPage(1)
  }, [search, filter])

  const sheetNode = sheet ? (
    <div className="adm-modal-backdrop" role="presentation" onMouseDown={() => !busy && closeSheet()}>
      <div
        className="adm-modal"
        role="dialog"
        aria-modal="true"
        aria-label={sheet === 'add' ? 'Create wallet' : 'Edit wallet'}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="adm-modal-head">
          <h2>{sheet === 'add' ? 'Create Wallet' : 'Edit Wallet'}</h2>
          <button type="button" className="adm-icon-btn" aria-label="Close" onClick={closeSheet}>
            <IconClose size={16} />
          </button>
        </div>
        {error ? <div className="adm-alert danger">{error}</div> : null}
        <form className="adm-form-stack" onSubmit={submit}>
          <label className="adm-field">
            <span>Wallet Name</span>
            <input
              value={form.name}
              onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
              placeholder="e.g. Rent 2027"
              required
            />
          </label>
          <label className="adm-field">
            <span>Category</span>
            <select value={form.category} onChange={(e) => setForm((f) => ({ ...f, category: e.target.value }))}>
              {categories.map((category) => (
                <option key={category}>{category}</option>
              ))}
            </select>
          </label>
          <label className="adm-field">
            <span>Target Amount (optional)</span>
            <input
              value={form.target}
              onChange={(e) => setForm((f) => ({ ...f, target: e.target.value.replace(/[^\d,.]/g, '') }))}
              inputMode="decimal"
              placeholder="e.g. 500,000"
            />
          </label>
          <label className="adm-field">
            <span>Note (optional)</span>
            <input
              value={form.description}
              onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
              placeholder="Why this matters"
            />
          </label>
          <div className="adm-modal-actions">
            <button type="button" className="adm-btn ghost" onClick={closeSheet} disabled={busy}>
              Cancel
            </button>
            <button type="submit" className="adm-btn primary" disabled={busy}>
              {busy ? 'Saving…' : sheet === 'add' ? 'Create Wallet' : 'Save Changes'}
            </button>
          </div>
        </form>
      </div>
    </div>
  ) : undefined

  if (loading) {
    return (
      <div className="c-page">
        <div className="adm-loading inline">
          <span className="adm-spinner" /> Loading wallets…
        </div>
      </div>
    )
  }

  if (selected) {
    const progress =
      selected.target_amount_kobo > 0
        ? Math.min(100, Math.round((selected.balance_kobo / selected.target_amount_kobo) * 100))
        : null
    return (
      <div className="c-page">
        <div className="c-page-head">
          <div>
            <h1>{selected.name}</h1>
            <AdminBreadcrumb items={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Wallets', to: '/wallets' }, { label: selected.name }]} />
          </div>
          <div className="c-page-tools">
            <button type="button" className="adm-btn ghost" onClick={() => openEdit(selected)}>
              Edit wallet
            </button>
            <button type="button" className="adm-btn ghost" onClick={() => setSelectedId(null)}>
              Back to wallets
            </button>
          </div>
        </div>

        {notice ? <div className="adm-alert success">{notice}</div> : null}
        {error && !sheet ? <div className="adm-alert danger">{error}</div> : null}

        <div className="c-wallet-detail-grid">
          <section className="c-card c-wallet-summary-card">
            <div className="c-wallet-detail-top">
              <span className={`adm-wallet-tile tone-${walletTone(selected.category)}`}>
                <WalletGlyph category={selected.category} />
              </span>
              <div>
                <strong>{selected.name}</strong>
                <span className="adm-cat-pill">{titleCase(selected.category)}</span>
              </div>
              <span className={`adm-pill ${selected.linked_split_rule_id ? 'success' : 'neutral'}`}>
                {selected.linked_split_rule_id ? 'In a split' : 'No rule'}
              </span>
            </div>
            <div className="c-wallet-balance-block">
              <span>Available balance</span>
              <strong>{koboToNaira(selected.balance_kobo)}</strong>
            </div>
            {selected.description ? <p className="c-wallet-note">{selected.description}</p> : null}
            {progress !== null ? (
              <div className="c-progress-wrap">
                <div className="c-progress">
                  <span style={{ width: `${progress}%` }} />
                </div>
                <span>
                  {progress}% of {koboToNaira(selected.target_amount_kobo)}
                </span>
              </div>
            ) : (
              <span className="adm-muted">No target set</span>
            )}
            {selected.linked_split_rule_name ? (
              <div className="c-linked-rule">
                Linked rule <strong>{selected.linked_split_rule_name}</strong>
              </div>
            ) : null}
          </section>

          <section className="c-card">
            <h2 className="c-card-sub">Move money</h2>
            <label className="adm-field">
              <span>Amount (₦)</span>
              <input
                value={amount}
                onChange={(e) => setAmount(e.target.value.replace(/[^\d,.]/g, ''))}
                inputMode="decimal"
                placeholder="10,000"
              />
            </label>
            <div className="c-move-actions">
              <button type="button" className="adm-btn primary" onClick={() => void move('fund')} disabled={busy || !amount}>
                {busy ? 'Working…' : 'Add from salary'}
              </button>
              <button type="button" className="adm-btn ghost" onClick={() => void move('withdraw')} disabled={busy || !amount}>
                Move to salary
              </button>
            </div>
            <button type="button" className="c-danger-link" onClick={() => void remove()} disabled={busy}>
              Delete Wallet
            </button>
          </section>
        </div>

        <section className="c-panel">
          <div className="c-panel-head">
            <h2>Wallet activity</h2>
          </div>
          {activity.length === 0 ? (
            <div className="adm-empty">Money movements for this wallet will show here.</div>
          ) : (
            <div className="c-table-wrap">
              <table className="c-table">
                <thead>
                  <tr>
                    <th>Reference</th>
                    <th>Type</th>
                    <th>Date</th>
                    <th>Status</th>
                    <th className="right">Amount</th>
                  </tr>
                </thead>
                <tbody>
                  {activity.map((tx) => {
                    const status = txStatusLabel(tx.status)
                    return (
                      <tr key={tx.id}>
                        <td className="adm-mono">{tx.reference || tx.id.slice(0, 8)}</td>
                        <td>{titleCase(tx.type)}</td>
                        <td>{dateTimeRows(tx.created_at)}</td>
                        <td>
                          <Pill tone={status.tone}>{status.label}</Pill>
                        </td>
                        <td className="right c-amount">{koboToNaira(tx.amount_kobo)}</td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}
        </section>
        {sheetNode}
      </div>
    )
  }

  return (
    <>
      <div className="c-wallet-mobile">
        <h1 className="cwm-title">Destination</h1>
        <div className="cwm-tabs">
          <Link to="/wallets" className="active">Wallet</Link>
          <Link to="/beneficiaries">Beneficiary</Link>
        </div>

        {wallets.length === 0 ? (
          <div className="adm-empty">
            <p>No wallets yet. Create a wallet to give part of your salary a purpose.</p>
            <button type="button" className="adm-btn primary" onClick={openAdd}>
              Create Wallet
            </button>
          </div>
        ) : (
          <>
            <div className="cwm-carousel">
              {wallets.map((wallet) => {
                const tone = walletTone(wallet.category)
                const progress =
                  wallet.target_amount_kobo > 0
                    ? Math.min(100, Math.round((wallet.balance_kobo / wallet.target_amount_kobo) * 100))
                    : null
                return (
                  <div key={wallet.id} className={`cwm-wallet-card tone-${tone}`}>
                    <div className="cwm-wallet-top">
                      <span className={`adm-wallet-tile tone-${tone}`}>
                        <WalletGlyph category={wallet.category} />
                      </span>
                      <div className="cwm-wallet-name">
                        <strong>{wallet.name}</strong>
                        <em>{titleCase(wallet.category)}</em>
                      </div>
                      <strong className="cwm-wallet-amount">
                        <CountUp value={wallet.balance_kobo} />
                      </strong>
                    </div>
                    <div className="cwm-wallet-meta">
                      <span>Target: {wallet.target_amount_kobo ? koboToNaira(wallet.target_amount_kobo) : '—'}</span>
                      <span>{progress !== null ? `${progress}%` : ''}</span>
                    </div>
                    {progress !== null ? (
                      <div className="c-progress small">
                        <span style={{ width: `${progress}%` }} />
                      </div>
                    ) : null}
                    <div className="cwm-wallet-foot">
                      <span>Created: {new Date(wallet.created_at).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })}</span>
                      <button type="button" className="cwm-view" onClick={() => setSelectedId(wallet.id)}>
                        View wallet →
                      </button>
                    </div>
                  </div>
                )
              })}
            </div>
            <div className="cwm-dots">
              {wallets.slice(0, 5).map((_, i) => (
                <span key={i} className={i === 0 ? 'active' : ''} />
              ))}
            </div>
          </>
        )}

        <button type="button" className="cwm-create" onClick={openAdd}>
          + Create Wallet
        </button>

        <section className="cwm-activity">
          <div className="cwm-activity-head">
            <strong>Recent Activity</strong>
            <Link to="/activity">See all</Link>
          </div>
          {allActivity.length === 0 ? (
            <div className="adm-empty">No wallet activity yet.</div>
          ) : (
            allActivity.slice(0, 5).map((tx) => {
              const status = txStatusLabel(tx.status)
              const wallet = tx.wallet_id ? wallets.find((w) => w.id === tx.wallet_id) : undefined
              return (
                <div key={tx.id} className="cwm-tx">
                  <span className="cam-icon tone-green">
                    <IconTransfer size={16} />
                  </span>
                  <div className="cwm-tx-text">
                    <strong>{wallet ? `${wallet.name} Wallet` : titleCase(tx.type)}</strong>
                    <em>{new Date(tx.created_at).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })}</em>
                  </div>
                  <div className="cwm-tx-right">
                    <strong className="out">-{koboToNaira(tx.amount_kobo)}</strong>
                    <em className="cam-status success">{status.label}</em>
                  </div>
                </div>
              )
            })
          )}
        </section>
      </div>

      <div className="c-wallet-desktop">
        <div className="c-page">
          <div className="c-page-head">
            <div>
              <h1>Wallets</h1>
          <AdminBreadcrumb items={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Wallets' }]} />
        </div>
        <button type="button" className="adm-btn primary" onClick={openAdd}>
          + Create Wallet
        </button>
      </div>

      {notice ? <div className="adm-alert success">{notice}</div> : null}
      {error && !sheet ? <div className="adm-alert danger">{error}</div> : null}

      {wallets.length === 0 ? (
        <div className="adm-empty">
          <p>No wallets yet. Create a wallet to give part of your salary a purpose.</p>
          <button type="button" className="adm-btn primary" onClick={openAdd}>
            Create Wallet
          </button>
        </div>
      ) : (
        <>
          <section className="c-card">
            <div className="c-card-head">
              <h2>Total in wallets</h2>
            </div>
            <div className="c-wallet-summary">
              <strong>
                <CountUp value={totalKobo} />
              </strong>
              <span>
                {wallets.length} wallet{wallets.length === 1 ? '' : 's'}
              </span>
            </div>
          </section>

          <div className="c-wallet-grid">
            {wallets.map((wallet) => {
              const tone = walletTone(wallet.category)
              const progress =
                wallet.target_amount_kobo > 0
                  ? Math.min(100, Math.round((wallet.balance_kobo / wallet.target_amount_kobo) * 100))
                  : null
              return (
                <button
                  type="button"
                  key={wallet.id}
                  className={`c-wallet-card tone-${tone}`}
                  onClick={() => {
                    setSelectedId(wallet.id)
                    setError('')
                    setNotice('')
                  }}
                >
                  <span className={`adm-wallet-tile tone-${tone}`}>
                    <WalletGlyph category={wallet.category} />
                  </span>
                  <div className="c-wallet-card-text">
                    <strong>{wallet.name}</strong>
                    <em>{titleCase(wallet.category)}</em>
                    {progress !== null ? (
                      <span className="c-wallet-progress">
                        <span className="c-progress small">
                          <span style={{ width: `${progress}%` }} />
                        </span>
                        <small>
                          {progress}% of {koboToNaira(wallet.target_amount_kobo)}
                        </small>
                      </span>
                    ) : null}
                    <span className="c-wallet-rule">
                      {wallet.linked_split_rule_id ? 'In a split' : 'No rule'}
                    </span>
                  </div>
                  <div className="c-wallet-card-side">
                    <strong>
                      <CountUp value={wallet.balance_kobo} />
                    </strong>
                    <IconChevronRight size={16} />
                  </div>
                </button>
              )
            })}
          </div>

          <section className="c-panel">
            <div className="c-panel-head">
              <h2>All Wallet Activity</h2>
              <div className="c-panel-tools">
                <SearchBox value={search} onChange={setSearch} placeholder="Search" />
                <FilterTabs
                  tabs={[
                    { key: 'all', label: 'All' },
                    { key: 'wallet', label: 'Wallets' },
                    { key: 'beneficiary', label: 'Beneficiary' },
                  ]}
                  value={filter}
                  onChange={setFilter}
                />
              </div>
            </div>
            {visibleActivity.length === 0 ? (
              <div className="adm-empty">No wallet activity yet.</div>
            ) : (
              <div className="c-table-wrap">
                <table className="c-table">
                  <thead>
                    <tr>
                      <th>Reference</th>
                      <th>Destination</th>
                      <th>Category</th>
                      <th>Date</th>
                      <th>Status</th>
                      <th className="right">Amount</th>
                    </tr>
                  </thead>
                  <tbody>
                    {visibleActivity.map((tx) => {
                      const status = txStatusLabel(tx.status)
                      const wallet = tx.wallet_id ? walletMap.get(tx.wallet_id) : undefined
                      return (
                        <tr key={tx.id}>
                          <td className="adm-mono">{tx.reference || tx.id.slice(0, 8)}</td>
                          <td>{wallet ? `${wallet.name} Wallet` : titleCase(tx.type)}</td>
                          <td>
                            <span className="adm-cat-pill">{wallet ? titleCase(wallet.category) : titleCase(tx.type)}</span>
                          </td>
                          <td>{dateTimeRows(tx.created_at)}</td>
                          <td>
                            <Pill tone={status.tone}>{status.label}</Pill>
                          </td>
                          <td className="right c-amount">{koboToNaira(tx.amount_kobo)}</td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            )}
            <div className="c-panel-foot">
              <span>Showing {visibleActivity.length} of {filteredActivity.length} entries</span>
              <Pagination page={safePage} pageCount={pageCount} onChange={setPage} />
            </div>
          </section>
        </>
      )}
    </div>
      </div>
      {sheetNode}
    </>
  )
}
