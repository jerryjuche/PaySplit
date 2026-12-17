import { useEffect, useState } from 'react'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { Bank, Beneficiary } from '../types'
import { MobileShell } from '../components/MobileShell'
import { ChevronRightIcon } from '../components/ProfileIcons'
import { Alert } from '../ui'

const categories = ['Family', 'Personal', 'Rent', 'Utilities', 'Education', 'Bills', 'Other']

function shortDate(value?: string) {
  if (!value) return '—'
  const date = new Date(value.length === 10 ? `${value}T00:00:00` : value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}

const emptyForm = {
  name: '',
  category: 'Family',
  narration: '',
  bank_code: '',
  bank_name: '',
  account_number: '',
}

export function BeneficiariesPage() {
  const [items, setItems] = useState<Beneficiary[]>([])
  const [banks, setBanks] = useState<Bank[]>([])
  const [testMode, setTestMode] = useState(false)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [sheet, setSheet] = useState<'add' | 'edit' | null>(null)
  const [editId, setEditId] = useState<string | null>(null)
  const [form, setForm] = useState(emptyForm)
  const [resolving, setResolving] = useState(false)
  const [resolvedName, setResolvedName] = useState('')

  async function load() {
    try {
      const [benRes, bankRes] = await Promise.all([
        api.beneficiaries(),
        api.banks().catch(() => ({ banks: [] as Bank[], test_mode: false })),
      ])
      setItems(benRes.beneficiaries)
      setBanks(bankRes.banks)
      setTestMode(Boolean(bankRes.test_mode))
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load beneficiaries.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
  }, [])

  useLiveEvent(() => {
    void load()
  }, 'money.updated')

  function closeSheet() {
    setSheet(null)
    setEditId(null)
    setForm(emptyForm)
    setResolvedName('')
    setError('')
  }

  function openAdd() {
    setForm(emptyForm)
    setResolvedName('')
    setEditId(null)
    setError('')
    setNotice('')
    setSheet('add')
  }

  function openEdit(beneficiary: Beneficiary) {
    setForm({
      name: beneficiary.name,
      category: beneficiary.category,
      narration: beneficiary.narration ?? '',
      bank_code: beneficiary.bank_code,
      bank_name: beneficiary.bank_name,
      account_number: beneficiary.account_number,
    })
    setResolvedName(beneficiary.account_name)
    setEditId(beneficiary.id)
    setError('')
    setNotice('')
    setSheet('edit')
  }

  async function resolve() {
    if (form.account_number.length !== 10 || !form.bank_code) {
      setError('Enter a 10-digit account number and choose a bank first.')
      return
    }
    setError('')
    setResolving(true)
    try {
      const res = await api.resolveAccount(form.account_number, form.bank_code)
      setResolvedName(res.account.account_name)
      setNotice('Account verified.')
    } catch (err) {
      setResolvedName('')
      setError(err instanceof Error ? err.message : 'Could not resolve that account.')
    } finally {
      setResolving(false)
    }
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    if (!form.name.trim()) {
      setError('Enter a display name.')
      return
    }
    if (sheet === 'add' && !resolvedName) {
      setError('Resolve the account name before saving.')
      return
    }
    setBusy(true)
    try {
      if (sheet === 'edit' && editId) {
        await api.updateBeneficiary(editId, {
          name: form.name.trim(),
          category: form.category,
          narration: form.narration.trim(),
        })
        setNotice('Beneficiary updated.')
      } else {
        await api.createBeneficiary({
          name: form.name.trim(),
          category: form.category,
          narration: form.narration.trim(),
          bank_code: form.bank_code,
          bank_name: form.bank_name,
          account_number: form.account_number,
        })
        setNotice('Beneficiary saved.')
      }
      closeSheet()
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the beneficiary.')
    } finally {
      setBusy(false)
    }
  }

  async function remove() {
    if (!editId) return
    if (!window.confirm('Delete this beneficiary?')) return
    setBusy(true)
    setError('')
    try {
      await api.deleteBeneficiary(editId)
      setNotice('Beneficiary deleted.')
      closeSheet()
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete the beneficiary.')
    } finally {
      setBusy(false)
    }
  }

  const sheetNode = sheet ? (
    <div className="m-sheet-backdrop" role="presentation" onMouseDown={() => !busy && closeSheet()}>
      <div className="m-sheet" role="dialog" aria-modal="true" aria-label={sheet === 'add' ? 'Add beneficiary' : 'Edit beneficiary'} onMouseDown={(e) => e.stopPropagation()}>
        <div className="m-sheet-head">
          <h2>{sheet === 'add' ? 'Add Beneficiary' : 'Edit Beneficiary'}</h2>
          <button type="button" className="m-sheet-close" aria-label="Close" onClick={closeSheet}>
            ×
          </button>
        </div>
        {notice ? <Alert tone="success">{notice}</Alert> : null}
        {error ? <Alert tone="danger">{error}</Alert> : null}
        <form className="pf-form" onSubmit={submit}>
          <label className="pf-field">
            <span>Display Name</span>
            <input
              value={form.name}
              onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
              placeholder="e.g. Funke Adebayo"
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
            <span>Bank</span>
            <select
              value={form.bank_code}
              onChange={(e) => {
                const bank = banks.find((item) => item.code === e.target.value)
                setForm((f) => ({ ...f, bank_code: e.target.value, bank_name: bank?.name ?? '' }))
                setResolvedName('')
              }}
              disabled={sheet === 'edit'}
              required
            >
              <option value="">Choose a bank</option>
              {banks.map((bank) => (
                <option key={`${bank.code}-${bank.slug}`} value={bank.code}>
                  {bank.name}
                </option>
              ))}
            </select>
          </label>
          <label className="pf-field">
            <span>Account Number</span>
            <input
              inputMode="numeric"
              maxLength={10}
              value={form.account_number}
              onChange={(e) => {
                setForm((f) => ({ ...f, account_number: e.target.value.replace(/\D/g, '') }))
              }}
              placeholder={sheet === 'edit' ? 'Saved account' : '0123456789'}
              disabled={sheet === 'edit'}
              required
            />
          </label>
          {sheet === 'add' ? (
            <button type="button" className="m-resolve-btn" onClick={resolve} disabled={resolving}>
              {resolving ? 'Resolving…' : resolvedName ? `Verified: ${resolvedName}` : 'Resolve account'}
            </button>
          ) : (
            <div className="m-verify-note">Verified: {resolvedName || 'Saved account'}</div>
          )}
          <label className="pf-field">
            <span>Note (optional)</span>
            <input
              value={form.narration}
              onChange={(e) => setForm((f) => ({ ...f, narration: e.target.value }))}
              placeholder="e.g. Monthly support"
            />
          </label>
          {testMode && sheet === 'add' ? (
            <p className="m-hint">Test mode: use Zenith Bank (057) with account 1000000001.</p>
          ) : null}
          <div className="m-sheet-actions">
            <button type="button" className="m-btn-ghost" onClick={closeSheet} disabled={busy}>
              Cancel
            </button>
            <button type="submit" className="m-btn-primary" disabled={busy}>
              {busy ? 'Saving…' : sheet === 'add' ? 'Save Beneficiary' : 'Save Changes'}
            </button>
          </div>
          {sheet === 'edit' ? (
            <button type="button" className="m-btn-danger" onClick={remove} disabled={busy}>
              Delete Beneficiary
            </button>
          ) : null}
        </form>
      </div>
    </div>
  ) : undefined

  return (
    <MobileShell
      title="Beneficiaries"
      backTo="/dashboard"
      right={
        <button type="button" className="m-top-action" onClick={openAdd}>
          Add
        </button>
      }
      overlay={sheetNode}
    >
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error && !sheet ? <Alert tone="danger">{error}</Alert> : null}
      {loading ? (
        <div className="pf-empty">Loading beneficiaries…</div>
      ) : items.length === 0 ? (
        <div className="pf-empty">
          <p>No beneficiaries yet. Add the accounts you pay often, then include them in your salary split.</p>
          <button type="button" className="p-btn pf-empty-btn" onClick={openAdd}>
            Add Beneficiary
          </button>
        </div>
      ) : (
        <div className="bene-list">
          {items.map((beneficiary) => (
            <button type="button" className="bene-row" key={beneficiary.id} onClick={() => openEdit(beneficiary)}>
              <span className="bene-main">
                <strong>{beneficiary.name}</strong>
                <span>{beneficiary.bank_name}</span>
              </span>
              <span className="bene-side">
                <span className={`bene-next ${beneficiary.has_active_rule ? '' : 'muted'}`}>
                  {beneficiary.has_active_rule ? 'Next Split' : 'Not in a split'}
                </span>
                <span className={`bene-date ${beneficiary.has_active_rule ? '' : 'off'}`}>
                  {beneficiary.has_active_rule ? shortDate(beneficiary.next_split_date) : 'Add rule'}
                </span>
              </span>
              <span className="bene-arrow">
                <ChevronRightIcon size={16} />
              </span>
            </button>
          ))}
        </div>
      )}
    </MobileShell>
  )
}
