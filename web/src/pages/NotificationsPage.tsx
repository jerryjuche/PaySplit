import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import type { Dashboard } from '../types'

export function NotificationsListPage() {
  const [data, setData] = useState<Dashboard | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let active = true
    api
      .dashboard()
      .then((d) => {
        if (active) setData(d.dashboard)
      })
      .catch(() => undefined)
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [])

  const notifications = data?.notifications || []

  return (
    <div className="c-notif-page">
      <header className="c-notif-header">
        <Link to="/dashboard" className="circle-back" aria-label="Go back">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <path d="M15 18l-6-6 6-6" />
          </svg>
        </Link>
        <h1>Notifications</h1>
      </header>

      <div className="c-notif-tabs">
        <button type="button" className="active">All</button>
        <button type="button">Unread</button>
        <button type="button">Read</button>
      </div>

      <section className="c-notif-group">
        <h2>Today</h2>
        {loading ? (
          <div className="c-notif-card">
            <div>
              <strong>Loading…</strong>
            </div>
          </div>
        ) : notifications.length === 0 ? (
          <div className="c-notif-card">
            <div>
              <strong>No notifications yet</strong>
            </div>
          </div>
        ) : (
          notifications.map((n: Dashboard['notifications'][number], i: number) => (
            <div key={i} className="c-notif-card">
              <span className="c-notif-icon blue">
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                  <path d="M12 2l3 6 6 1-4.5 4 1 6-5.5-3-5.5 3 1-6L3 9l6-1z" />
                </svg>
              </span>
              <div>
                <strong>{n.title}</strong>
                <p>{n.body}</p>
              </div>
            </div>
          ))
        )}
      </section>
    </div>
  )
}