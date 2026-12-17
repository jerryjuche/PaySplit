import { useEffect, useState } from 'react'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { Transaction, Wallet } from '../types'
import { MobileShell } from '../components/MobileShell'
import { ChevronRightIcon } from '../components/ProfileIcons'
import { Alert, StatusBadge, formatDate, koboToNaira, nairaToKobo, titleCase } from '../ui'

const categories = ['Savings', 'Rent', 'Utilities', 'Education', 'Emergency', 'Family', 'Personal', 'Other']

const emptyForm = { name: '', category: 'Savings', target: '', description: '' }

export function WalletsPage() {
  const [wallets, setWallets] = useState<Wallet[]>([])
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [activity, setActivity] = useState<Transaction[]>([])
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [sheet, setSheet] = useState<'add' | 'edit' | null>(null)
  const [form, setForm] = useState(emptyForm)
  const [amount, setAmount] = useState('')

  const selected = wallets.find((wallet) => wallet.id === selectedId) ?? null

  async function load() {
    try {
      const res = await api.wallets()
      setWallets(res.wallets)
      setSelectedId((current) => {
        if (!current) return null
        return res.wallets.some((wallet) => wallet.id === current) ? current : null
      })
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load wallets.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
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
    if (selectedId) {
      void api
        .walletActivity(selectedId)
        .then((res) => setActivity(res.transactions))
        .catch(() => undefined)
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

  const sheetNode = sheet ? (
    <div className="m-sheet-backdrop" role="presentation" onMouseDown={() => !busy && closeSheet()}>
      <div
        className="m-sheet"
        role="dialog"
        aria-modal="true"
        aria-label={sheet === 'add' ? 'Create wallet' : 'Edit wallet'}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="m-sheet-head">
          <h2>{sheet === 'add' ? 'Create Wallet' : 'Edit Wallet'}</h2>
          <button type="button" className="m-sheet-close" aria-label="Close" onClick={closeSheet}>
            ×
          </button>
        </div>
        {error ? <Alert tone="danger">{error}</Alert> : null}
        <form className="pf-form" onSubmit={submit}>
          <label className="pf-field">
            <span>Wallet Name</span>
            <input
              value={form.name}
              onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
              placeholder="e.g. Rent 2027"
              required
            />
          </label>
          <label className="pf-field">
            <span>Category</span>
            <select value={form.category} onChange={(e) => setForm((f) => ({ ...f, category: e.target.value }))}>
              {categories.map((category) => (
                <option key={category}>{category}</option>
              ))}
            </select>
          </label>
          <label className="pf-field">
            <span>Target Amount (optional)</span>
            <input
              value={form.target}
              onChange={(e) => setForm((f) => ({ ...f, target: e.target.value.replace(/[^\d,.]/g, '') }))}
              inputMode="decimal"
              placeholder="e.g. 500,000"
            />
          </label>
          <label className="pf-field">
            <span>Note (optional)</span>
            <input
              value={form.description}
              onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
              placeholder="Why this matters"
            />
          </label>
          <div className="m-sheet-actions">
            <button type="button" className="m-btn-ghost" onClick={closeSheet} disabled={busy}>
              Cancel
            </button>
            <button type="submit" className="m-btn-primary" disabled={busy}>
              {busy ? 'Saving…' : sheet === 'add' ? 'Create Wallet' : 'Save Changes'}
            </button>
          </div>
        </form>
      </div>
    </div>
  ) : undefined

  if (loading) {
    return (
      <MobileShell title="Wallets" tabbar>
        <div className="pf-empty">Loading wallets…</div>
      </MobileShell>
    )
  }

  if (selected) {
    const progress =
      selected.target_amount_kobo > 0
        ? Math.min(100, Math.round((selected.balance_kobo / selected.target_amount_kobo) * 100))
        : null
    return (
      <MobileShell
        title={selected.name}
        tabbar
        onBack={() => {
          setSelectedId(null)
          setError('')
          setNotice('')
        }}
        right={
          <button type="button" className="m-top-action" onClick={() => openEdit(selected)}>
            Edit
          </button>
        }
        overlay={sheetNode}
      >
        {notice ? <Alert tone="success">{notice}</Alert> : null}
        {error && !sheet ? <Alert tone="danger">{error}</Alert> : null}

        <section className="pf-card wl-detail">
          <div className="wl-detail-top">
            <span className="wl-icon">{selected.name.slice(0, 1).toUpperCase()}</span>
            <span className="badge badge-neutral">{titleCase(selected.category)}</span>
            <StatusBadge status={selected.linked_split_rule_id ? 'active' : 'draft'} />
          </div>
          <span className="wl-detail-label">Available balance</span>
          <strong className="wl-detail-balance">{koboToNaira(selected.balance_kobo)}</strong>
          {selected.description ? <p className="wl-detail-note">{selected.description}</p> : null}
          {progress !== null ? (
            <div className="wl-progress-wrap">
              <div className="progress large">
                <span style={{ width: `${progress}%` }} />
              </div>
              <span className="wl-progress-text">
                {progress}% of {koboToNaira(selected.target_amount_kobo)}
              </span>
            </div>
          ) : (
            <span className="wl-progress-text">No target set</span>
          )}
          {selected.linked_split_rule_name ? (
            <div className="wl-linked-rule">
              Linked rule <strong>{selected.linked_split_rule_name}</strong>
            </div>
          ) : null}
        </section>

        <section className="pf-card wl-move-card">
          <h2 className="wl-card-title">Move money</h2>
          <label className="pf-field">
            <span>Amount (₦)</span>
            <input
              value={amount}
              onChange={(e) => setAmount(e.target.value.replace(/[^\d,.]/g, ''))}
              inputMode="decimal"
              placeholder="10,000"
            />
          </label>
          <div className="wl-move-actions">
            <button
              type="button"
              className="m-btn-primary"
              onClick={() => void move('fund')}
              disabled={busy || !amount}
            >
              Add from salary
            </button>
            <button
              type="button"
              className="m-btn-ghost"
              onClick={() => void move('withdraw')}
              disabled={busy || !amount}
            >
              Move to salary
            </button>
          </div>
        </section>

        <section className="pf-card wl-activity-card">
          <h2 className="wl-card-title">Wallet activity</h2>
          {activity.length === 0 ? (
            <p className="wl-empty">Money movements for this wallet will show here.</p>
          ) : (
            <div className="wl-activity-list">
              {activity.map((tx) => (
                <div className="wl-activity-row" key={tx.id}>
                  <div className="wl-activity-main">
                    <strong>{titleCase(tx.type)}</strong>
                    <span>{tx.memo || tx.reference || '—'}</span>
                    <em>{formatDate(tx.created_at)}</em>
                  </div>
                  <div className="wl-activity-side">
                    <strong>{koboToNaira(tx.amount_kobo)}</strong>
                    <StatusBadge status={tx.status} />
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>

        <button type="button" className="m-btn-danger wl-delete" onClick={() => void remove()} disabled={busy}>
          Delete Wallet
        </button>
      </MobileShell>
    )
  }

  const totalKobo = wallets.reduce((sum, wallet) => sum + wallet.balance_kobo, 0)

  return (
    <MobileShell
      title="Wallets"
      tabbar
      right={
        <button type="button" className="m-top-action" onClick={openAdd}>
          Add
        </button>
      }
      overlay={sheetNode}
    >
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error && !sheet ? <Alert tone="danger">{error}</Alert> : null}

      {wallets.length === 0 ? (
        <div className="pf-empty">
          <p>No wallets yet. Create a wallet to give part of your salary a purpose.</p>
          <button type="button" className="p-btn pf-empty-btn" onClick={openAdd}>
            Create Wallet
          </button>
        </div>
      ) : (
        <>
          <section className="pf-card wl-summary">
            <span>Total in wallets</span>
            <strong>{koboToNaira(totalKobo)}</strong>
            <em>
              {wallets.length} wallet{wallets.length === 1 ? '' : 's'}
            </em>
          </section>

          <div className="wl-list">
            {wallets.map((wallet) => {
              const pct =
                wallet.target_amount_kobo > 0
                  ? Math.min(100, Math.round((wallet.balance_kobo / wallet.target_amount_kobo) * 100))
                  : null
              return (
                <button
                  type="button"
                  className="wl-row"
                  key={wallet.id}
                  onClick={() => {
                    setSelectedId(wallet.id)
                    setError('')
                    setNotice('')
                  }}
                >
                  <span className="wl-icon">{wallet.name.slice(0, 1).toUpperCase()}</span>
                  <span className="wl-row-main">
                    <strong>{wallet.name}</strong>
                    <span>
                      {titleCase(wallet.category)}
                      {wallet.linked_split_rule_id ? ' · In a split' : ' · No rule'}
                    </span>
                    {pct !== null ? (
                      <span className="wl-row-progress">
                        <span className="progress">
                          <span style={{ width: `${pct}%` }} />
                        </span>
                        <em>
                          {pct}% of {koboToNaira(wallet.target_amount_kobo)}
                        </em>
                      </span>
                    ) : null}
                  </span>
                  <span className="wl-row-side">
                    <strong>{koboToNaira(wallet.balance_kobo)}</strong>
                    <ChevronRightIcon size={16} />
                  </span>
                </button>
              )
            })}
          </div>

          <button type="button" className="sp-add-link" onClick={openAdd}>
            + Create another wallet
          </button>
        </>
      )}
    </MobileShell>
  )
}
