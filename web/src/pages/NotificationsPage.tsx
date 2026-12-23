import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { AnimatePresence, m } from 'motion/react'
import { formatDate } from '../ui'
import { useNotifications } from '../notifications'
import type { DashboardNotification } from '../types'
import {
  IconBanknote,
  IconBell,
  IconCheck,
  IconChevronLeft,
  IconReceipt,
  IconSliders,
} from '../components/AdminIcons'

type Tab = 'all' | 'unread' | 'read'

function NotificationIcon({ id }: { id: string }) {
  if (id.startsWith('salary:')) return <IconBanknote size={18} />
  if (id.startsWith('run:')) return <IconSliders size={18} />
  return <IconReceipt size={18} />
}

function dayGroup(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return 'Earlier'
  const now = new Date()
  const sameDay =
    date.getFullYear() === now.getFullYear() &&
    date.getMonth() === now.getMonth() &&
    date.getDate() === now.getDate()
  if (sameDay) return 'Today'
  const yesterday = new Date(now)
  yesterday.setDate(now.getDate() - 1)
  const isYesterday =
    date.getFullYear() === yesterday.getFullYear() &&
    date.getMonth() === yesterday.getMonth() &&
    date.getDate() === yesterday.getDate()
  return isYesterday ? 'Yesterday' : 'Earlier'
}

function groupNotifications(list: DashboardNotification[]) {
  const order = ['Today', 'Yesterday', 'Earlier']
  const groups = new Map<string, DashboardNotification[]>()
  for (const item of list) {
    const key = dayGroup(item.created_at)
    const bucket = groups.get(key)
    if (bucket) bucket.push(item)
    else groups.set(key, [item])
  }
  return order
    .filter((key) => groups.has(key))
    .map((key) => ({ label: key, items: groups.get(key) ?? [] }))
}

export function NotificationsListPage() {
  const { notifications, loading, error, toggleRead, markAllRead } = useNotifications()
  const [tab, setTab] = useState<Tab>('all')

  const unreadCount = notifications.filter((n) => !n.read).length
  const readCount = notifications.length - unreadCount

  const filtered = useMemo(() => {
    const sorted = [...notifications].sort(
      (a, b) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime(),
    )
    if (tab === 'unread') return sorted.filter((n) => !n.read)
    if (tab === 'read') return sorted.filter((n) => n.read)
    return sorted
  }, [notifications, tab])

  const groups = useMemo(() => groupNotifications(filtered), [filtered])

  return (
    <div className="c-notif-page">
      <header className="c-notif-header">
        <Link to="/dashboard" className="circle-back" aria-label="Go back">
          <IconChevronLeft size={18} />
        </Link>
        <div className="c-notif-heading">
          <h1>Notifications</h1>
          <p>
            {unreadCount > 0
              ? `${unreadCount} unread ${unreadCount === 1 ? 'update' : 'updates'}`
              : 'You are all caught up'}
          </p>
        </div>
        <button
          type="button"
          className="c-notif-markall"
          onClick={() => void markAllRead()}
          disabled={unreadCount === 0}
        >
          <IconCheck size={15} /> Mark all read
        </button>
      </header>

      <div className="c-notif-tabs" role="tablist" aria-label="Filter notifications">
        {(
          [
            { key: 'all', label: 'All', count: notifications.length },
            { key: 'unread', label: 'Unread', count: unreadCount },
            { key: 'read', label: 'Read', count: readCount },
          ] as const
        ).map((item) => (
          <button
            key={item.key}
            type="button"
            role="tab"
            aria-selected={tab === item.key}
            className={tab === item.key ? 'active' : ''}
            onClick={() => setTab(item.key)}
          >
            {item.label}
            <span className="c-notif-count">{item.count}</span>
          </button>
        ))}
      </div>

      {error ? <div className="c-notif-error">{error}</div> : null}

      {loading && notifications.length === 0 ? (
        <div className="c-notif-empty">
          <span className="adm-spinner" /> Loading notifications…
        </div>
      ) : filtered.length === 0 ? (
        <m.div
          className="c-notif-empty"
          initial={{ opacity: 0, y: 8 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.25, ease: [0.22, 1, 0.36, 1] }}
        >
          <span className="c-notif-empty-icon">
            <IconBell size={22} />
          </span>
          <strong>
            {tab === 'unread'
              ? 'No unread notifications'
              : tab === 'read'
                ? 'No read notifications yet'
                : 'No notifications yet'}
          </strong>
          <p>
            {tab === 'unread'
              ? 'Every update has been read.'
              : 'Salary, split and transfer updates will appear here.'}
          </p>
        </m.div>
      ) : (
        <AnimatePresence initial={false} mode="popLayout">
          {groups.map((group) => (
            <m.section
              key={`${tab}-${group.label}`}
              className="c-notif-group"
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              transition={{ duration: 0.2 }}
            >
              <h2>{group.label}</h2>
              {group.items.map((n, index) => (
                <m.div
                  key={n.id}
                  layout
                  initial={{ opacity: 0, y: 10 }}
                  animate={{ opacity: 1, y: 0 }}
                  exit={{ opacity: 0, scale: 0.98 }}
                  transition={{
                    duration: 0.28,
                    delay: Math.min(index * 0.05, 0.25),
                    ease: [0.22, 1, 0.36, 1],
                  }}
                >
                  <button
                    type="button"
                    className={`c-notif-card ${n.read ? 'is-read' : 'is-unread'}`}
                    onClick={() => void toggleRead(n.id)}
                    aria-pressed={n.read}
                    aria-label={`${n.title}. ${n.read ? 'Mark as unread' : 'Mark as read'}`}
                  >
                    <span className="c-notif-icon">
                      <NotificationIcon id={n.id} />
                    </span>
                    <span className="c-notif-content">
                      <span className="c-notif-title-row">
                        <strong>{n.title}</strong>
                        {!n.read ? <span className="c-notif-new">New</span> : null}
                      </span>
                      <span className="c-notif-body-text">{n.body}</span>
                      <span className="c-notif-meta">
                        {formatDate(n.created_at)} · {n.read ? 'Tap to mark unread' : 'Tap to mark read'}
                      </span>
                    </span>
                    <span className={`c-notif-toggle ${n.read ? 'is-read' : ''}`} aria-hidden="true">
                      {n.read ? <IconCheck size={14} /> : <span className="c-notif-unread-dot" />}
                    </span>
                  </button>
                </m.div>
              ))}
            </m.section>
          ))}
        </AnimatePresence>
      )}
    </div>
  )
}
