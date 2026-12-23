import { useEffect, useState } from 'react'
import { api } from './api'
import type { DashboardNotification } from './types'

let cache: DashboardNotification[] = []
let fetched = false
const subscribers = new Set<(list: DashboardNotification[]) => void>()

function emit(next: DashboardNotification[]) {
  cache = next
  subscribers.forEach((fn) => fn(next))
}

export function setNotificationCache(list: DashboardNotification[]) {
  emit(list)
}

async function fetchNotifications() {
  const res = await api.dashboard()
  fetched = true
  emit(res.dashboard.notifications ?? [])
}

export function useNotifications() {
  const [list, setList] = useState<DashboardNotification[]>(cache)
  const [loading, setLoading] = useState(!fetched)
  const [error, setError] = useState('')

  useEffect(() => {
    subscribers.add(setList)
    return () => {
      subscribers.delete(setList)
    }
  }, [])

  useEffect(() => {
    if (fetched) return
    let active = true
    setLoading(true)
    fetchNotifications()
      .catch(() => {
        if (active) setError('Could not load notifications.')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [])

  async function refresh() {
    setLoading(true)
    try {
      await fetchNotifications()
      setError('')
    } catch {
      setError('Could not load notifications.')
    } finally {
      setLoading(false)
    }
  }

  async function toggleRead(id: string) {
    const target = cache.find((n) => n.id === id)
    if (!target) return
    const nextRead = !target.read
    emit(cache.map((n) => (n.id === id ? { ...n, read: nextRead } : n)))
    try {
      await api.markNotificationsRead([id], nextRead)
      setError('')
    } catch {
      emit(cache.map((n) => (n.id === id ? { ...n, read: !nextRead } : n)))
      setError('Could not save that change. Try again.')
    }
  }

  async function markAllRead() {
    const ids = cache.filter((n) => !n.read).map((n) => n.id)
    if (ids.length === 0) return
    const previous = cache
    emit(cache.map((n) => (n.read ? n : { ...n, read: true })))
    try {
      await api.markNotificationsRead(ids, true)
      setError('')
    } catch {
      emit(previous)
      setError('Could not mark all as read. Try again.')
    }
  }

  return { notifications: list, loading, error, refresh, toggleRead, markAllRead }
}
