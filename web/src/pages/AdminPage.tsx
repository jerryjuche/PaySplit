import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { useAuth } from '../auth'
import { useLiveEvent } from '../live'
import type { AdminOverview, AdminUserListItem, PayinIntent } from '../types'
import { koboToNaira, titleCase } from '../ui'
import {
  AdminAvatar,
  AdminStatCard,
  Pill,
  SearchBox,
  greetingFor,
  LongDate,
  shortId,
  txStatusLabel,
} from '../components/adminUi'
import { IconChevronRight, IconEye } from '../components/AdminIcons'

export function AdminPage() {
  const { user } = useAuth()
  const [overview, setOverview] = useState<AdminOverview | null>(null)
  const [users, setUsers] = useState<AdminUserListItem[]>([])
  const [payins, setPayins] = useState<PayinIntent[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [userSearch, setUserSearch] = useState('')
  const [paySearch, setPaySearch] = useState('')

  async function load() {
    try {
      const [ovRes, usersRes, payinRes] = await Promise.all([
        api.adminOverview(),
        api.adminUsers({ limit: 100 }),
        api.adminPayins(),
      ])
      setOverview(ovRes.overview)
      setUsers(usersRes.users)
      setPayins(payinRes.payins)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the admin overview.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useLiveEvent(() => {
    void load()
  }, 'admin.updated')

  const now = useMemo(() => new Date(), [])
  const displayName = user?.full_name || user?.first_name || user?.email || 'Admin'
  const firstName = user?.first_name || displayName.split(' ')[0]

  const filteredUsers = useMemo(() => {
    const q = userSearch.trim().toLowerCase()
    if (!q) return users
    return users.filter(
      (item) =>
        (item.user.full_name || '').toLowerCase().includes(q) ||
        (item.user.email || '').toLowerCase().includes(q),
    )
  }, [users, userSearch])

  const userById = useMemo(() => {
    const map = new Map<string, AdminUserListItem>()
    users.forEach((item) => map.set(item.user.id, item))
    return map
  }, [users])

  const filteredPayins = useMemo(() => {
    const q = paySearch.trim().toLowerCase()
    if (!q) return payins
    return payins.filter((payin) => {
      const owner = userById.get(payin.user_id)
      const haystack = [
        payin.reference || '',
        payin.user_name || owner?.user.full_name || '',
        payin.user_email || owner?.user.email || '',
      ]
        .join(' ')
        .toLowerCase()
      return haystack.includes(q)
    })
  }, [payins, paySearch, userById])

  if (loading) {
    return (
      <div className="adm-loading">
        <span className="adm-spinner" /> Loading admin overview…
      </div>
    )
  }

  const total = overview?.total_users ?? 0
  const verified = overview?.verified_users ?? 0
  const unverified = overview?.unverified_users ?? 0
  const rate = total > 0 ? Math.round((verified / total) * 100) : 0
  const paidEmployees = users.filter((item) => (item.total_salary_paid_kobo ?? 0) > 0).length
  const recentUsers = filteredUsers.slice(0, 7)
  const recentPayins = filteredPayins.slice(0, 7)

  return (
    <div className="adm-page">
      <div className="adm-greeting">
        <h1>
          {greetingFor(now)}, {firstName}!
        </h1>
        <p>{LongDate(now)}</p>
      </div>

      {error ? <div className="adm-alert danger">{error}</div> : null}

      <div className="adm-stat-grid four">
        <AdminStatCard
          label="Total Users"
          value={total}
          note="Enrolled Employees"
          linkLabel="Browse/view all"
          to="/admin/users"
          tone="blue"
        />
        <AdminStatCard
          label="Verified Users"
          value={verified}
          note={`${rate}% verification rate`}
          to="/admin/users?filter=verified"
          tone="blue"
        />
        <AdminStatCard
          label="Pending Verification"
          value={unverified}
          note="Pending compliance ID review"
          to="/admin/users?filter=unverified"
          tone="blue"
        />
        <AdminStatCard
          label="Total Salary Paid"
          value={koboToNaira(overview?.total_salary_paid_in_kobo ?? 0)}
          note={`disbursed to ${paidEmployees} employee${paidEmployees === 1 ? '' : 's'}`}
          to="/admin/operations"
          tone="blue"
        />
      </div>

      <div className="adm-two-col">
        <section className="adm-panel">
          <div className="adm-panel-head">
            <h2>Recent Users</h2>
            <SearchBox value={userSearch} onChange={setUserSearch} placeholder="Search" />
          </div>
          {recentUsers.length === 0 ? (
            <div className="adm-empty">No users match that search.</div>
          ) : (
            <div className="adm-table-wrap">
              <table className="adm-table">
                <thead>
                  <tr>
                    <th>Employee</th>
                    <th>Joined</th>
                    <th>Verification</th>
                    <th>Status</th>
                    <th className="right">Action</th>
                  </tr>
                </thead>
                <tbody>
                  {recentUsers.map((item) => (
                    <tr key={item.user.id}>
                      <td data-label="">
                        <div className="adm-person">
                          <div>
                            <strong>{item.user.full_name || 'Unnamed'}</strong>
                            <span>{item.user.email}</span>
                          </div>
                        </div>
                      </td>
                      <td data-label="Joined">{new Date(item.user.created_at).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })}</td>
                      <td data-label="Verification">{item.user.kyc_status === 'approved' ? 'Verified' : titleCase(item.user.kyc_status || 'Unverified')}</td>
                      <td data-label="Status">
                        <Pill tone={item.va_status === 'active' ? 'success' : 'neutral'}>
                          {item.va_status === 'active' ? 'Active' : 'Pending'}
                        </Pill>
                      </td>
                      <td data-label="Action" className="right">
                        <Link to={`/admin/users/${item.user.id}`} className="adm-eye" aria-label={`View ${item.user.full_name || item.user.email}`}>
                          <IconEye size={18} />
                        </Link>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <div className="adm-panel-foot">
            <span>
              Showing {recentUsers.length} of {filteredUsers.length} activity entries
            </span>
            <Link to="/admin/users" className="adm-foot-link">
              View Full List <IconChevronRight size={14} />
            </Link>
          </div>
        </section>

        <section className="adm-panel">
          <div className="adm-panel-head">
            <h2>Recent Salary payment</h2>
            <SearchBox value={paySearch} onChange={setPaySearch} placeholder="Search" />
          </div>
          {recentPayins.length === 0 ? (
            <div className="adm-empty">No salary payments yet.</div>
          ) : (
            <div className="adm-table-wrap">
              <table className="adm-table">
                <thead>
                  <tr>
                    <th>Employee</th>
                    <th>Pay ID</th>
                    <th>Status</th>
                    <th className="right">Amount</th>
                    <th className="right">Action</th>
                  </tr>
                </thead>
                <tbody>
                  {recentPayins.map((payin) => {
                    const owner = userById.get(payin.user_id)
                    const name = payin.user_name || owner?.user.full_name || 'Unnamed'
                    const email = payin.user_email || owner?.user.email || ''
                    const status = txStatusLabel(payin.status)
                    return (
                      <tr key={payin.id}>
                        <td data-label="">
                          <div className="adm-person">
                            <AdminAvatar name={name} email={email} size="sm" />
                            <div>
                              <strong>{name}</strong>
                              <span>{email}</span>
                            </div>
                          </div>
                        </td>
                        <td data-label="Pay ID" className="adm-mono" title={payin.reference || payin.id}>
                          {payin.reference ? shortId(payin.reference, 16) : `pay-${payin.id.slice(0, 4)}`}
                        </td>
                        <td data-label="Status">
                          <Pill tone={status.tone}>{status.label}</Pill>
                        </td>
                        <td data-label="Amount" className="right adm-amount">-{koboToNaira(payin.amount_kobo)}</td>
                        <td data-label="Action" className="right">
                          <Link
                            to={`/admin/users/${payin.user_id}`}
                            className="adm-eye"
                            aria-label={`Open payment ${payin.reference || payin.id.slice(0, 8)}`}
                          >
                            <IconEye size={18} />
                          </Link>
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
              Showing {recentPayins.length} of {filteredPayins.length} activity entries
            </span>
            <Link to="/admin/operations" className="adm-foot-link">
              View Full Ledger <IconChevronRight size={14} />
            </Link>
          </div>
        </section>
      </div>
    </div>
  )
}
