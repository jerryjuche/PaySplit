import { useEffect, useState } from 'react'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { Bank, Beneficiary } from '../types'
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
  formatDate,
  titleCase,
} from '../ui'

const categories = ['Family', 'Personal', 'Rent', 'Utilities', 'Education', 'Bills', 'Other']

export function BeneficiariesPage() {
  const [items, setItems] = useState<Beneficiary[]>([])
  const [banks, setBanks] = useState<Bank[]>([])
  const [testMode, setTestMode] = useState(false)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [composer, setComposer] = useState(false)
  const [editId, setEditId] = useState<string | null>(null)
  const [form, setForm] = useState({
    name: '',
    category: 'Family',
    narration: '',
    bank_code: '',
    bank_name: '',
    account_number: '',
  })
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

  function reset() {
    setForm({ name: '', category: 'Family', narration: '', bank_code: '', bank_name: '', account_number: '' })
    setResolvedName('')
    setEditId(null)
    setComposer(false)
    setError('')
  }

  async function resolve() {
    if (form.account_number.length !== 10 || !form.bank_code) {
      setError('Enter a 10-digit account number and choose a bank.')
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
    setNotice('')
    if (!resolvedName) {
      setError('Resolve the account name before saving.')
      return
    }
    setBusy(true)
    try {
      if (editId) {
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
      reset()
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the beneficiary.')
    } finally {
      setBusy(false)
    }
  }

  function startEdit(beneficiary: Beneficiary) {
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
    setComposer(true)
    setError('')
    setNotice('')
  }

  async function remove(beneficiary: Beneficiary) {
    if (!window.confirm(`Delete ${beneficiary.name}?`)) return
    setError('')
    setNotice('')
    setBusy(true)
    try {
      await api.deleteBeneficiary(beneficiary.id)
      setNotice('Beneficiary deleted.')
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete the beneficiary.')
    } finally {
      setBusy(false)
    }
  }

  if (loading) return <Loading label="Loading beneficiaries…" />

  return (
    <>
      <PageHeader
        eyebrow="Payouts"
        title="Beneficiaries"
        description="Saved accounts for family, rent, utilities and bills."
        action={
          <Button
            onClick={() => {
              reset()
              setComposer((v) => !v)
            }}
          >
            {composer ? 'Close' : 'Add beneficiary'}
          </Button>
        }
      />
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error ? <Alert tone="danger">{error}</Alert> : null}

      {composer ? (
        <Card title={editId ? 'Edit beneficiary' : 'Add a payout account'}>
          <form onSubmit={submit} className="stack">
            <div className="form-grid two">
              <Field label="Display name">
                <Input
                  value={form.name}
                  onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                  placeholder="Mum"
                  required
                />
              </Field>
              <Field label="Category">
                <Select
                  value={form.category}
                  onChange={(e) => setForm((f) => ({ ...f, category: e.target.value }))}
                >
                  {categories.map((category) => (
                    <option key={category}>{category}</option>
                  ))}
                </Select>
              </Field>
            </div>
            <div className="form-grid three">
              <Field
                label="Bank"
                hint={testMode ? 'Test mode: choose Zenith Bank (057) with account 1000000001 for sandbox payouts.' : undefined}
              >
                <Select
                  value={form.bank_code}
                  onChange={(e) => {
                    const bank = banks.find((item) => item.code === e.target.value)
                    setForm((f) => ({ ...f, bank_code: e.target.value, bank_name: bank?.name ?? '' }))
                    setResolvedName('')
                  }}
                  disabled={Boolean(editId)}
                  required
                >
                  <option value="">Choose a bank</option>
                  {banks.map((bank) => (
                    <option key={`${bank.code}-${bank.slug}`} value={bank.code}>
                      {bank.name}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Account number">
                <Input
                  inputMode="numeric"
                  maxLength={10}
                  value={form.account_number}
                  onChange={(e) => {
                    setForm((f) => ({ ...f, account_number: e.target.value.replace(/\D/g, '') }))
                    setResolvedName('')
                  }}
                  disabled={Boolean(editId)}
                  placeholder="0123456789"
                  required
                />
              </Field>
              <Field label="Account name" hint={resolvedName || 'Resolve to verify'}>
                <Input value={resolvedName} readOnly placeholder="Bank-verified name" />
              </Field>
            </div>
            <div className="row gap end">
              <Button type="button" variant="secondary" onClick={resolve} loading={resolving} disabled={Boolean(editId)}>
                Resolve account
              </Button>
            </div>
            <Field label="Narration" hint="Optional note, e.g. Monthly support.">
              <Input
                value={form.narration}
                onChange={(e) => setForm((f) => ({ ...f, narration: e.target.value }))}
              />
            </Field>
            <div className="form-actions">
              <Button type="button" variant="ghost" onClick={reset}>
                Cancel
              </Button>
              <Button type="submit" loading={busy}>
                {editId ? 'Save changes' : 'Save beneficiary'}
              </Button>
            </div>
          </form>
        </Card>
      ) : null}

      {items.length === 0 ? (
        <Card>
          <Empty
            title="No beneficiaries yet"
            message="Add the accounts you pay regularly, then use them in split rules."
            action={<Button onClick={() => setComposer(true)}>Add your first beneficiary</Button>}
          />
        </Card>
      ) : (
        <div className="beneficiary-grid">
          {items.map((beneficiary) => (
            <Card key={beneficiary.id} className="beneficiary-card">
              <div className="row space">
                <div className="wallet-icon">{beneficiary.name.slice(0, 1).toUpperCase()}</div>
              </div>
              <h3>{beneficiary.name}</h3>
              <p className="muted">{titleCase(beneficiary.category)}</p>
              <div className="beneficiary-account">
                <strong className="mono">{beneficiary.account_number}</strong>
                <span className="muted small">
                  {beneficiary.bank_name} · {beneficiary.account_name}
                </span>
              </div>
              {beneficiary.narration ? <p className="muted small">{beneficiary.narration}</p> : null}
              <div className="muted tiny">Saved {formatDate(beneficiary.created_at)}</div>
              <div className="row gap">
                <Button variant="ghost" onClick={() => startEdit(beneficiary)}>
                  Edit
                </Button>
                <Button variant="ghost" className="text-danger" onClick={() => remove(beneficiary)}>
                  Delete
                </Button>
              </div>
            </Card>
          ))}
        </div>
      )}
    </>
  )
}
