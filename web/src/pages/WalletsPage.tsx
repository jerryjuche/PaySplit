import { useEffect, useState } from 'react'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { Transaction, Wallet } from '../types'
import {
  Alert,
  Button,
  Card,
  Empty,
  Field,
  Input,
  Loading,
  PageHeader,
  Select,
  StatusBadge,
  formatDate,
  koboToNaira,
  nairaToKobo,
  titleCase,
} from '../ui'

const categories = ['Savings', 'Rent', 'Utilities', 'Education', 'Emergency', 'Family', 'Personal', 'Other']

export function WalletsPage() {
  const [wallets, setWallets] = useState<Wallet[]>([])
  const [selected, setSelected] = useState<Wallet | null>(null)
  const [activity, setActivity] = useState<Transaction[]>([])
  const [composer, setComposer] = useState(false)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [form, setForm] = useState({ name: '', category: 'Savings', target: '', description: '' })
  const [amount, setAmount] = useState('')
  const [editing, setEditing] = useState(false)
  const [editForm, setEditForm] = useState({ name: '', category: 'Savings', target: '', description: '' })

  async function load() {
    try {
      const res = await api.wallets()
      setWallets(res.wallets)
      setSelected((current) => {
        if (!current) return res.wallets[0] ?? null
        return res.wallets.find((wallet) => wallet.id === current.id) ?? res.wallets[0] ?? null
      })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load wallets.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
  }, [])

  useLiveEvent(() => {
    void load()
    if (selected) {
      void api
        .walletActivity(selected.id)
        .then((res) => setActivity(res.transactions))
        .catch(() => undefined)
    }
  }, 'money.updated')

  useEffect(() => {
    if (!selected) {
      setActivity([])
      return
    }
    setEditForm({
      name: selected.name,
      category: selected.category,
      target: selected.target_amount_kobo ? String(selected.target_amount_kobo / 100) : '',
      description: selected.description ?? '',
    })
    let active = true
    api
      .walletActivity(selected.id)
      .then((res) => active && setActivity(res.transactions))
      .catch(() => active && setActivity([]))
    return () => {
      active = false
    }
  }, [selected])

  async function create(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    setBusy(true)
    try {
      const res = await api.createWallet({
        name: form.name.trim(),
        category: form.category,
        target_amount_kobo: nairaToKobo(form.target),
        description: form.description.trim(),
      })
      setNotice('Wallet created.')
      setComposer(false)
      setForm({ name: '', category: 'Savings', target: '', description: '' })
      await load()
      setSelected(res.wallet)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create the wallet.')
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
      setNotice(kind === 'fund' ? 'Salary moved into wallet.' : 'Wallet money moved back to salary.')
      setAmount('')
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not move money.')
    } finally {
      setBusy(false)
    }
  }

  async function saveEdit(event: React.FormEvent) {
    event.preventDefault()
    if (!selected) return
    setError('')
    setNotice('')
    setBusy(true)
    try {
      await api.updateWallet(selected.id, {
        name: editForm.name.trim(),
        category: editForm.category,
        target_amount_kobo: nairaToKobo(editForm.target),
        description: editForm.description.trim(),
      })
      setNotice('Wallet updated.')
      setEditing(false)
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not update the wallet.')
    } finally {
      setBusy(false)
    }
  }

  async function remove() {
    if (!selected) return
    if (!window.confirm(`Delete "${selected.name}"? Money in the wallet must be moved out first.`)) return
    setError('')
    setNotice('')
    setBusy(true)
    try {
      await api.deleteWallet(selected.id)
      setSelected(null)
      setNotice('Wallet deleted.')
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete the wallet.')
    } finally {
      setBusy(false)
    }
  }

  if (loading) return <Loading label="Loading wallets…" />

  const progress = selected && selected.target_amount_kobo > 0
    ? Math.min(100, Math.round((selected.balance_kobo / selected.target_amount_kobo) * 100))
    : null

  return (
    <>
      <PageHeader
        eyebrow="Money"
        title="Wallets"
        description="Set aside money for goals. Move it in and out of your salary balance anytime."
        action={<Button onClick={() => setComposer((v) => !v)}>{composer ? 'Close' : 'New wallet'}</Button>}
      />
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error ? <Alert tone="danger">{error}</Alert> : null}

      {composer ? (
        <Card title="Create a wallet" className="composer">
          <form onSubmit={create} className="form-grid four">
            <Field label="Wallet name">
              <Input
                value={form.name}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                placeholder="Rent 2027"
                required
              />
            </Field>
            <Field label="Category">
              <Select value={form.category} onChange={(e) => setForm((f) => ({ ...f, category: e.target.value }))}>
                {categories.map((category) => (
                  <option key={category}>{category}</option>
                ))}
              </Select>
            </Field>
            <Field label="Target (₦)" hint="Optional">
              <Input
                inputMode="decimal"
                value={form.target}
                onChange={(e) => setForm((f) => ({ ...f, target: e.target.value }))}
                placeholder="500,000"
              />
            </Field>
            <Field label="Note" hint="Optional">
              <Input
                value={form.description}
                onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
                placeholder="Why this matters"
              />
            </Field>
            <div className="form-actions span-all">
              <Button type="submit" loading={busy}>
                Create wallet
              </Button>
            </div>
          </form>
        </Card>
      ) : null}

      {wallets.length === 0 ? (
        <Card>
          <Empty
            title="No wallets yet"
            message="Create a wallet to give part of your salary a purpose."
            action={<Button onClick={() => setComposer(true)}>Create your first wallet</Button>}
          />
        </Card>
      ) : (
        <div className="grid wallets-layout">
          <div className="wallet-cards">
            {wallets.map((wallet) => {
              const pct = wallet.target_amount_kobo > 0
                ? Math.min(100, Math.round((wallet.balance_kobo / wallet.target_amount_kobo) * 100))
                : null
              return (
                <button
                  type="button"
                  key={wallet.id}
                  className={`wallet-card ${selected?.id === wallet.id ? 'selected' : ''}`}
                  onClick={() => setSelected(wallet)}
                >
                  <div className="wallet-card-top">
                    <div className="wallet-icon">{wallet.name.slice(0, 1).toUpperCase()}</div>
                    <span className="badge badge-neutral">{titleCase(wallet.category)}</span>
                  </div>
                  <strong>{wallet.name}</strong>
                  <div className="wallet-balance">{koboToNaira(wallet.balance_kobo)}</div>
                  {pct !== null ? (
                    <>
                      <div className="progress">
                        <span style={{ width: `${pct}%` }} />
                      </div>
                      <div className="muted small">
                        {pct}% of {koboToNaira(wallet.target_amount_kobo)}
                      </div>
                    </>
                  ) : (
                    <div className="muted small">No target set</div>
                  )}
                </button>
              )
            })}
          </div>

          {selected ? (
            <div className="stack gap">
              <Card
                title={selected.name}
                action={<StatusBadge status={selected.linked_split_rule_id ? 'active' : 'draft'} />}
              >
                <div className="wallet-detail-balance">{koboToNaira(selected.balance_kobo)}</div>
                <p className="muted">{selected.description || 'No note added.'}</p>
                {progress !== null ? (
                  <div className="stack">
                    <div className="progress large">
                      <span style={{ width: `${progress}%` }} />
                    </div>
                    <div className="muted small">
                      {progress}% of {koboToNaira(selected.target_amount_kobo)}
                    </div>
                  </div>
                ) : null}
                {selected.linked_split_rule_name ? (
                  <div className="info-line">
                    Linked rule <strong>{selected.linked_split_rule_name}</strong>
                  </div>
                ) : null}

                <div className="stack">
                  <Field label="Amount (₦)">
                    <Input
                      inputMode="decimal"
                      value={amount}
                      onChange={(e) => setAmount(e.target.value)}
                      placeholder="10,000"
                    />
                  </Field>
                  <div className="row gap">
                    <Button onClick={() => move('fund')} loading={busy} disabled={!amount}>
                      Add from salary
                    </Button>
                    <Button variant="secondary" onClick={() => move('withdraw')} loading={busy} disabled={!amount}>
                      Move to salary
                    </Button>
                  </div>
                </div>

                <div className="row gap space">
                  <Button variant="ghost" onClick={() => setEditing((v) => !v)}>
                    {editing ? 'Close edit' : 'Edit wallet'}
                  </Button>
                  <Button variant="danger" onClick={remove} disabled={busy}>
                    Delete
                  </Button>
                </div>

                {editing ? (
                  <form onSubmit={saveEdit} className="stack edit-box">
                    <Field label="Name">
                      <Input
                        value={editForm.name}
                        onChange={(e) => setEditForm((f) => ({ ...f, name: e.target.value }))}
                        required
                      />
                    </Field>
                    <div className="form-grid two">
                      <Field label="Category">
                        <Select
                          value={editForm.category}
                          onChange={(e) => setEditForm((f) => ({ ...f, category: e.target.value }))}
                        >
                          {categories.map((category) => (
                            <option key={category}>{category}</option>
                          ))}
                        </Select>
                      </Field>
                      <Field label="Target (₦)">
                        <Input
                          inputMode="decimal"
                          value={editForm.target}
                          onChange={(e) => setEditForm((f) => ({ ...f, target: e.target.value }))}
                        />
                      </Field>
                    </div>
                    <Field label="Note">
                      <Input
                        value={editForm.description}
                        onChange={(e) => setEditForm((f) => ({ ...f, description: e.target.value }))}
                      />
                    </Field>
                    <Button type="submit" loading={busy}>
                      Save changes
                    </Button>
                  </form>
                ) : null}
              </Card>

              <Card title="Wallet activity">
                {activity.length === 0 ? (
                  <Empty title="No activity" message="Money movements for this wallet will show here." />
                ) : (
                  <div className="table-wrap">
                    <table>
                      <thead>
                        <tr>
                          <th>Type</th>
                          <th>Memo</th>
                          <th>Status</th>
                          <th className="right">Amount</th>
                          <th className="right">Date</th>
                        </tr>
                      </thead>
                      <tbody>
                        {activity.map((tx) => (
                          <tr key={tx.id}>
                            <td>{titleCase(tx.type)}</td>
                            <td className="muted">{tx.memo || tx.reference || '—'}</td>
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
            </div>
          ) : null}
        </div>
      )}
    </>
  )
}
