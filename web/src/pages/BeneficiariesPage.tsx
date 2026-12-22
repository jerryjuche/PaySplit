import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { Bank, Beneficiary } from '../types'
import { koboToNaira, titleCase } from '../ui'
import {
  AdminBreadcrumb,
  FilterTabs,
  Pagination,
  SearchBox,
  dateTimeRows,
} from '../components/adminUi'
import {
  IconChevronRight,
  IconClose,
  IconEye,
  IconPencil,
  IconTrash,
} from '../components/AdminIcons'

const categories = ['Family', 'Personal', 'Rent', 'Utilities', 'Education', 'Bills', 'Other']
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
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState('all')
  const [page, setPage] = useState(1)
  const [viewing, setViewing] = useState<Beneficiary | null>(null)
  const [deletingId, setDeletingId] = useState('')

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

  async function remove(id: string) {
    if (!window.confirm('Delete this beneficiary? Any linked split rules will be paused.')) return
    setDeletingId(id)
    setError('')
    setNotice('')
    try {
      await api.deleteBeneficiary(id)
      setNotice('Beneficiary deleted.')
      if (viewing?.id === id) setViewing(null)
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete the beneficiary.')
    } finally {
      setDeletingId('')
    }
  }

  const filtered = items.filter((b) => {
    const q = search.trim().toLowerCase()
    if (!q) return true
    return [b.name, b.bank_name, b.category, b.account_number].join(' ').toLowerCase().includes(q)
  })

  const PAGE = 10
  const pageCount = Math.max(1, Math.ceil(filtered.length / PAGE))
  const safePage = Math.min(page, pageCount)
  const visible = filtered.slice((safePage - 1) * PAGE, safePage * PAGE)

  useEffect(() => {
    setPage(1)
  }, [search, filter])

  const sheetNode = sheet ? (
    <div className="adm-modal-backdrop" role="presentation" onMouseDown={() => !busy && closeSheet()}>
      <div
        className="adm-modal"
        role="dialog"
        aria-modal="true"
        aria-label={sheet === 'add' ? 'Add beneficiary' : 'Edit beneficiary'}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="adm-modal-head">
          <h2>{sheet === 'add' ? 'Add Beneficiary' : 'Edit Beneficiary'}</h2>
          <button type="button" className="adm-icon-btn" aria-label="Close" onClick={closeSheet}>
            <IconClose size={16} />
          </button>
        </div>
        {notice ? <div className="adm-alert success">{notice}</div> : null}
        {error ? <div className="adm-alert danger">{error}</div> : null}
        <form className="adm-form-stack" onSubmit={submit}>
          <label className="adm-field">
            <span>Display Name</span>
            <input
              value={form.name}
              onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
              placeholder="e.g. Funke Adebayo"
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
          {sheet === 'add' ? (
            <>
              <label className="adm-field">
                <span>Bank</span>
                <select
                  value={form.bank_code}
                  onChange={(e) => {
                    const bank = banks.find((item) => item.code === e.target.value)
                    setForm((f) => ({ ...f, bank_code: e.target.value, bank_name: bank?.name ?? '' }))
                  }}
                >
                  <option value="">Select a bank</option>
                  {banks.map((bank) => (
                    <option key={bank.code} value={bank.code}>
                      {bank.name}
                    </option>
                  ))}
                </select>
              </label>
              <label className="adm-field">
                <span>Account Number (10 Digits)</span>
                <input
                  value={form.account_number}
                  onChange={(e) => setForm((f) => ({ ...f, account_number: e.target.value.replace(/\D/g, '').slice(0, 10) }))}
                  inputMode="numeric"
                  placeholder="e.g. 1234567890"
                  maxLength={10}
                />
              </label>
              <div className="adm-form-actions">
                <button
                  type="button"
                  className="adm-btn ghost"
                  onClick={() => void resolve()}
                  disabled={resolving || form.account_number.length !== 10 || !form.bank_code}
                >
                  {resolving ? 'Resolving…' : resolvedName ? `Verified: ${resolvedName}` : 'Resolve account'}
                </button>
              </div>
            </>
          ) : (
            <div className="adm-muted">Verified: {resolvedName || 'Saved account'}</div>
          )}
          <label className="adm-field">
            <span>Note (optional)</span>
            <input
              value={form.narration}
              onChange={(e) => setForm((f) => ({ ...f, narration: e.target.value }))}
              placeholder="e.g. Monthly support"
            />
          </label>
          {testMode && sheet === 'add' ? (
            <p className="adm-muted">Test mode: use Zenith Bank (057) with account 1000000001.</p>
          ) : null}
          <div className="adm-modal-actions">
            <button type="button" className="adm-btn ghost" onClick={closeSheet} disabled={busy}>
              Cancel
            </button>
            <button type="submit" className="adm-btn primary" disabled={busy}>
              {busy ? 'Saving…' : sheet === 'add' ? 'Save Beneficiary' : 'Save Changes'}
            </button>
          </div>
          {sheet === 'edit' ? (
            <button
              type="button"
              className="adm-btn danger"
              onClick={() => editId && void remove(editId)}
              disabled={busy}
            >
              Delete Beneficiary
            </button>
          ) : null}
        </form>
      </div>
    </div>
  ) : undefined

  if (loading) {
    return (
      <div className="c-page">
        <div className="adm-loading inline">
          <span className="adm-spinner" /> Loading beneficiaries…
        </div>
      </div>
    )
  }

  return (
    <>
      <div className="c-beneficiary-mobile">
        <h1 className="cwm-title">Destination</h1>
        <div className="cwm-tabs">
          <Link to="/wallets">Wallet</Link>
          <Link to="/beneficiaries" className="active">Beneficiary</Link>
        </div>

        {items.length === 0 ? (
          <div className="adm-empty">
            <p>No beneficiaries yet. Add the accounts you pay often, then include them in your salary split.</p>
            <button type="button" className="adm-btn primary" onClick={openAdd}>
              Add Beneficiary
            </button>
          </div>
        ) : (
          <div className="cbm-list">
            {items.map((b) => (
              <button
                key={b.id}
                type="button"
                className="cbm-card"
                onClick={() => setViewing(b)}
              >
                <div className="cbm-left">
                  <strong>{b.name}</strong>
                  <em>{b.bank_name}</em>
                </div>
                <div className="cbm-right">
                  <span className="cbm-next-label">Next Split</span>
                  <span className="cbm-next-date">
                    {b.has_active_rule && b.next_split_date
                      ? new Date(b.next_split_date).toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
                      : b.has_active_rule
                      ? 'Scheduled'
                      : 'Not in a split'}
                  </span>
                </div>
                <IconChevronRight size={16} />
              </button>
            ))}
          </div>
        )}

        <button type="button" className="cwm-create" onClick={openAdd}>
          + Add Beneficiary
        </button>
      </div>

      <div className="c-beneficiary-desktop">
        <div className="c-page">
          <div className="c-page-head">
            <div>
              <h1>Beneficiaries</h1>
          <AdminBreadcrumb items={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Beneficiaries' }]} />
        </div>
        <button type="button" className="adm-btn primary" onClick={openAdd}>
          + Add Beneficiary
        </button>
      </div>

      {notice ? <div className="adm-alert success">{notice}</div> : null}
      {error ? <div className="adm-alert danger">{error}</div> : null}

      {items.length === 0 ? (
        <div className="adm-empty">
          <p>No beneficiaries yet. Add the accounts you pay often, then include them in your salary split.</p>
          <button type="button" className="adm-btn primary" onClick={openAdd}>
            Add Beneficiary
          </button>
        </div>
      ) : (
        <section className="c-panel">
          <div className="c-panel-head">
            <h2>All Beneficiary</h2>
            <div className="c-panel-tools">
              <SearchBox value={search} onChange={setSearch} placeholder="Search" />
              <FilterTabs
                tabs={[
                  { key: 'all', label: 'All' },
                  { key: 'active', label: 'In a split' },
                  { key: 'inactive', label: 'Not in a split' },
                ]}
                value={filter}
                onChange={setFilter}
              />
            </div>
          </div>
          <div className="c-table-wrap">
            <table className="c-table">
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Bank</th>
                  <th>Account</th>
                  <th>Category</th>
                  <th>Next Split</th>
                  <th className="right">Actions</th>
                </tr>
              </thead>
              <tbody>
                {visible
                  .filter((b) => {
                    if (filter === 'active' && !b.has_active_rule) return false
                    if (filter === 'inactive' && b.has_active_rule) return false
                    return true
                  })
                  .map((b) => (
                    <tr key={b.id}>
                      <td>
                        <strong>{b.name}</strong>
                      </td>
                      <td>{b.bank_name}</td>
                      <td className="adm-mono">{b.account_number}</td>
                      <td>
                        <span className="adm-cat-pill">{titleCase(b.category)}</span>
                      </td>
                      <td>
                        <span className={`bene-next ${b.has_active_rule ? '' : 'muted'}`}>
                          {b.has_active_rule ? (b.next_split_date ? new Date(b.next_split_date).toLocaleDateString('en-US', { month: 'short', day: 'numeric' }) : 'Scheduled') : 'Not in a split'}
                        </span>
                      </td>
                      <td className="right">
                        <div className="adm-row-actions">
                          <button
                            type="button"
                            className="adm-eye"
                            aria-label={`View ${b.name}`}
                            onClick={() => setViewing(b)}
                          >
                            <IconEye size={17} />
                          </button>
                          <button
                            type="button"
                            className="adm-eye"
                            aria-label={`Edit ${b.name}`}
                            onClick={() => openEdit(b)}
                          >
                            <IconPencil size={16} />
                          </button>
                          <button
                            type="button"
                            className="adm-eye danger"
                            aria-label={`Delete ${b.name}`}
                            disabled={deletingId === b.id}
                            onClick={() => void remove(b.id)}
                          >
                            <IconTrash size={16} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
              </tbody>
            </table>
          </div>
          <div className="c-panel-foot">
            <span>Showing {visible.length} of {filtered.length} beneficiaries</span>
            <Pagination page={safePage} pageCount={pageCount} onChange={setPage} />
          </div>
        </section>
      )}
    </div>
      </div>

      {sheetNode}

      {viewing ? (
        <div className="adm-modal-backdrop" role="presentation" onMouseDown={() => setViewing(null)}>
          <div className="adm-modal" role="dialog" aria-modal="true" aria-label="Beneficiary details" onMouseDown={(e) => e.stopPropagation()}>
            <div className="adm-modal-head">
              <h2>{viewing.name}</h2>
              <button type="button" className="adm-icon-btn" aria-label="Close" onClick={() => setViewing(null)}>
                <IconClose size={16} />
              </button>
            </div>
            <div className="c-tx-kv">
              <div>
                <span>Bank</span>
                <strong>{viewing.bank_name}</strong>
              </div>
              <div>
                <span>Account number</span>
                <strong className="adm-mono">{viewing.account_number}</strong>
              </div>
              <div>
                <span>Account name</span>
                <strong>{viewing.account_name}</strong>
              </div>
              <div>
                <span>Category</span>
                <strong>{titleCase(viewing.category)}</strong>
              </div>
              <div>
                <span>Linked rule</span>
                <strong>{viewing.has_active_rule ? 'Active' : 'Not in a split'}</strong>
              </div>
              <div>
                <span>Next split</span>
                <strong>
                  {viewing.has_active_rule && viewing.next_split_date
                    ? new Date(viewing.next_split_date).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
                    : '—'}
                </strong>
              </div>
              {viewing.narration ? (
                <div>
                  <span>Note</span>
                  <strong>{viewing.narration}</strong>
                </div>
              ) : null}
            </div>
            <div className="adm-modal-actions">
              <button type="button" className="adm-btn ghost" onClick={() => { setViewing(null); openEdit(viewing) }}>
                Edit
              </button>
              <button type="button" className="adm-btn danger" onClick={() => void remove(viewing.id)}>
                Delete
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </>
  )
}
