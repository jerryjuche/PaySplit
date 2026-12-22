import { useEffect, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { AdminOverview, AdminUserListItem } from '../types'
import { koboToNaira, titleCase } from '../ui'
import {
  AdminBreadcrumb,
  AdminStatCard,
  FilterTabs,
  Pagination,
  PaySalaryModal,
  Pill,
  SearchBox,
  dateTimeRows,
  ineligibleLabel,
  isPaidThisMonth,
  maskNumber,
  ordinal,
} from '../components/adminUi'
import { IconEye, IconTrash } from '../components/AdminIcons'

const PAGE_SIZE = 10

const filterTabs = [
  { key: 'all', label: 'All' },
  { key: 'verified', label: 'Verified' },
  { key: 'unverified', label: 'Unverified' },
]

export function AdminUsersPage() {
  const [params, setParams] = useSearchParams()
  const initialQ = params.get('q') ?? ''
  const initialFilter = params.get('filter') ?? 'all'
  const [query, setQuery] = useState(initialQ)
  const [filter, setFilter] = useState(['all', 'verified', 'unverified'].includes(initialFilter) ? initialFilter : 'all')
  const [users, setUsers] = useState<AdminUserListItem[]>([])
  const [overview, setOverview] = useState<AdminOverview | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [page, setPage] = useState(1)
  const [payUser, setPayUser] = useState<AdminUserListItem | null>(null)
  const [notice, setNotice] = useState('')
  const [deletingId, setDeletingId] = useState('')

  async function load(q: string) {
    try {
      const [usersRes, ovRes] = await Promise.all([
        api.adminUsers({ q: q.trim(), limit: 200 }),
        api.adminOverview(),
      ])
      setUsers(usersRes.users)
      setOverview(ovRes.overview)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load users.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void load(query)
    }, query ? 250 : 0)
    return () => window.clearTimeout(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [query])

  useEffect(() => {
    const next = new URLSearchParams()
    if (query.trim()) next.set('q', query.trim())
    if (filter !== 'all') next.set('filter', filter)
    const current = params.toString()
    if (next.toString() !== current) setParams(next, { replace: true })
    setPage(1)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [query, filter])

  useLiveEvent(() => {
    void load(query)
  }, 'admin.updated')

  async function deleteUser(item: AdminUserListItem) {
    if (
      !window.confirm(
        `Delete user ${item.user.full_name || item.user.email}? Their account, wallets, rules and beneficiaries will be removed. Financial history is retained.`,
      )
    ) {
      return
    }
    setError('')
    setNotice('')
    setDeletingId(item.user.id)
    try {
      await api.adminDeleteUser(item.user.id)
      setNotice('User deleted.')
      await load(query)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete the user.')
    } finally {
      setDeletingId('')
    }
  }

  const filtered = useMemo(() => {
    if (filter === 'verified') return users.filter((item) => item.user.kyc_status === 'approved')
    if (filter === 'unverified') return users.filter((item) => item.user.kyc_status !== 'approved')
    return users
  }, [users, filter])

  const pageCount = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE))
  const safePage = Math.min(page, pageCount)
  const visible = filtered.slice((safePage - 1) * PAGE_SIZE, safePage * PAGE_SIZE)

  const total = overview?.total_users ?? 0
  const verified = overview?.verified_users ?? 0
  const unverified = overview?.unverified_users ?? 0
  const rate = total > 0 ? Math.round((verified / total) * 100) : 0

  return (
    <div className="adm-page">
      <div className="adm-page-title">
        <h1>Users</h1>
        <AdminBreadcrumb items={[{ label: 'Dashboard', to: '/admin' }, { label: 'Manage Users' }]} />
      </div>

      {notice ? <div className="adm-alert success">{notice}</div> : null}
      {error ? <div className="adm-alert danger">{error}</div> : null}

      <div className="adm-stat-grid three">
        <AdminStatCard
          label="Total Users"
          value={total}
          note="Enrolled Employees"
          tone="blue"
        />
        <AdminStatCard
          label="Verified Users"
          value={verified}
          note={`${rate}% verification rate`}
          tone="blue"
        />
        <AdminStatCard
          label="Pending Verification"
          value={unverified}
          note="Pending compliance ID review"
          tone="blue"
        />
      </div>

      <section className="adm-panel">
        <div className="adm-panel-head">
          <h2>All Employee</h2>
          <div className="adm-panel-tools">
            <SearchBox value={query} onChange={setQuery} placeholder="Search" />
            <FilterTabs tabs={filterTabs} value={filter} onChange={setFilter} />
          </div>
        </div>

        {loading ? (
          <div className="adm-loading inline">
            <span className="adm-spinner" /> Loading users…
          </div>
        ) : visible.length === 0 ? (
          <div className="adm-empty">No users found. Try a different search or filter.</div>
        ) : (
          <div className="adm-table-wrap">
            <table className="adm-table users-table">
              <thead>
                <tr>
                  <th>Employee</th>
                  <th>Country</th>
                  <th>Date Joined</th>
                  <th>KYC Verification</th>
                  <th>Salary Account</th>
                  <th className="right">Total Amount paid</th>
                  <th>Pay date</th>
                  <th className="right">Salary Amount</th>
                  <th className="right">Action</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((item) => {
                  const approved = item.user.kyc_status === 'approved'
                  const paid = isPaidThisMonth(item.last_salary_paid_at)
                  return (
                    <tr key={item.user.id}>
                      <td data-label="">
                        <div className="adm-person">
                          <div>
                            <strong>{item.user.full_name || 'Unnamed'}</strong>
                            <span>{item.user.email}</span>
                          </div>
                        </div>
                      </td>
                      <td data-label="Country">{item.user.country || '—'}</td>
                      <td data-label="Date joined">{dateTimeRows(item.user.created_at)}</td>
                      <td data-label="KYC verification">
                        {approved ? (
                          <>
                            <span className="adm-green-text">Verified</span>
                            <div className="adm-sub">BVN + Biometrics ID</div>
                          </>
                        ) : (
                          <>
                            <span className="adm-amber-text">{titleCase(item.user.kyc_status || 'unverified')}</span>
                            <div className="adm-sub">KYC not complete</div>
                          </>
                        )}
                      </td>
                      <td data-label="Salary account">
                        {item.virtual_account_number ? (
                          <>
                            <div>{item.virtual_bank_name || 'Providus Bank'} / PaySplit</div>
                            <div className="adm-sub">{maskNumber(item.virtual_account_number)} NGN</div>
                          </>
                        ) : (
                          <>
                            <div className="adm-muted">No salary account</div>
                            <div className="adm-sub">{titleCase(item.va_status || 'none')}</div>
                          </>
                        )}
                      </td>
                      <td data-label="Total amount paid" className="right adm-strong">{koboToNaira(item.total_salary_paid_kobo ?? 0)}</td>
                      <td data-label="Pay date">{item.user.expected_salary_day ? ordinal(item.user.expected_salary_day) : '—'}</td>
                      <td data-label="Salary amount" className="right adm-strong">
                        {item.user.monthly_salary_kobo ? koboToNaira(item.user.monthly_salary_kobo) : '—'}
                      </td>
                      <td data-label="Action" className="right">
                        <div className="adm-row-actions adm-row-actions-wrap">
                          {paid ? <Pill tone="success">Paid this month</Pill> : null}
                          <button
                            type="button"
                            className="adm-btn primary sm"
                            disabled={!item.payin_eligible}
                            title={item.payin_eligible ? 'Seed salary for this customer' : ineligibleLabel(item.ineligible_reason)}
                            onClick={() => {
                              setNotice('')
                              setPayUser(item)
                            }}
                          >
                            Seed money
                          </button>
                          <Link
                            to={`/admin/users/${item.user.id}`}
                            className="adm-eye"
                            aria-label={`View ${item.user.full_name || item.user.email}`}
                          >
                            <IconEye size={18} />
                          </Link>
                          <button
                            type="button"
                            className="adm-eye danger"
                            aria-label={`Delete ${item.user.full_name || item.user.email}`}
                            title="Delete user"
                            disabled={deletingId === item.user.id}
                            onClick={() => void deleteUser(item)}
                          >
                            <IconTrash size={17} />
                          </button>
                        </div>
                        {!item.payin_eligible ? (
                          <div className="adm-sub">{ineligibleLabel(item.ineligible_reason)}</div>
                        ) : null}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}

        <div className="adm-panel-foot">
          <span>
            Showing {visible.length} of {filtered.length} activity entries
          </span>
          <Pagination page={safePage} pageCount={pageCount} onChange={setPage} />
        </div>
      </section>

      {payUser ? (
        <PaySalaryModal
          user={payUser}
          onClose={() => setPayUser(null)}
          onDone={(message) => {
            setNotice(message)
            void load(query)
          }}
        />
      ) : null}
    </div>
  )
}
