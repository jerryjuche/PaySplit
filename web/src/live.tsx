import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { api, loadTokens } from './api'
import { useAuth } from './auth'
import type { LiveEvent } from './types'

export type LiveToast = {
  id: number
  tone: 'info' | 'success' | 'warning' | 'danger'
  message: string
}

type LiveContextValue = {
  connected: boolean
  subscribe: (listener: (event: LiveEvent) => void) => () => void
  toasts: LiveToast[]
  dismissToast: (id: number) => void
}

const LiveContext = createContext<LiveContextValue | null>(null)

function eventMessage(event: LiveEvent): { tone: LiveToast['tone']; message: string } | null {
  const payload = (event.payload ?? {}) as Record<string, unknown>
  const reason = typeof payload.reason === 'string' ? payload.reason : ''
  switch (event.type) {
    case 'money.updated':
      switch (reason) {
        case 'salary_split':
          return { tone: 'success', message: 'Salary received and your split rules ran.' }
        case 'transfer_succeeded':
          return { tone: 'success', message: 'A beneficiary transfer was sent.' }
        case 'transfer_failed':
          return { tone: 'danger', message: 'A beneficiary transfer failed. The money went back to your salary account.' }
        case 'run_now':
          return { tone: 'success', message: 'Your manual split was processed.' }
        case 'wallet_movement':
          return { tone: 'info', message: 'Your wallet and salary balances were updated.' }
        default:
          return { tone: 'info', message: 'Your balances were updated.' }
      }
    case 'kyc.updated':
      if (payload.kyc_status === 'approved') return { tone: 'success', message: 'Your identity verification is approved.' }
      if (payload.kyc_status === 'action_required') return { tone: 'warning', message: 'Verification needs your action.' }
      return { tone: 'info', message: 'Verification status updated.' }
    case 'account.updated':
      return { tone: 'success', message: 'Your salary account is ready.' }
    case 'notification.created': {
      const title = typeof payload.title === 'string' ? payload.title : 'New notification'
      return { tone: 'info', message: title }
    }
    case 'admin.updated':
      return { tone: 'info', message: 'Platform activity updated.' }
    default:
      return null
  }
}

export function LiveUpdatesProvider({ children }: { children: ReactNode }) {
  const { user, isAdmin } = useAuth()
  const [connected, setConnected] = useState(false)
  const [toasts, setToasts] = useState<LiveToast[]>([])
  const listeners = useRef(new Set<(event: LiveEvent) => void>())
  const toastSeq = useRef(0)

  const pushToast = useCallback((toast: Omit<LiveToast, 'id'>) => {
    const id = ++toastSeq.current
    setToasts((current) => [...current.slice(-3), { ...toast, id }])
    window.setTimeout(() => {
      setToasts((current) => current.filter((item) => item.id !== id))
    }, 6500)
  }, [])

  const dismissToast = useCallback((id: number) => {
    setToasts((current) => current.filter((item) => item.id !== id))
  }, [])

  const subscribe = useCallback((listener: (event: LiveEvent) => void) => {
    listeners.current.add(listener)
    return () => {
      listeners.current.delete(listener)
    }
  }, [])

  useEffect(() => {
    if (!user) {
      setConnected(false)
      return
    }
    let stopped = false
    let controller: AbortController | null = null
    const storageKey = `paysplit.lastEvent.${user.id}.${isAdmin ? 'admin' : 'user'}`
    let lastId = Number(sessionStorage.getItem(storageKey) ?? '') || 0
    let attempt = 0

    async function connect() {
      attempt += 1
      const path = `/api/v1${isAdmin ? '/admin' : ''}/events${lastId > 0 ? `?last_event_id=${lastId}` : ''}`
      controller = new AbortController()
      try {
        const token = loadTokens()?.access_token
        if (!token) {
          stopped = true
          return
        }
        const res = await fetch(path, {
          headers: { Accept: 'text/event-stream', Authorization: `Bearer ${token}` },
          credentials: 'same-origin',
          signal: controller.signal,
        })
        if (res.status === 401) {
          // Let the shared API client refresh the access token, then retry.
          await api.me().catch(() => undefined)
          throw new Error('unauthorized')
        }
        if (!res.ok || !res.body) throw new Error(`stream failed (${res.status})`)
        setConnected(true)
        attempt = 0
        const reader = res.body.getReader()
        const decoder = new TextDecoder()
        let buffer = ''
        while (!stopped) {
          const { value, done } = await reader.read()
          if (done) break
          buffer += decoder.decode(value, { stream: true })
          let splitAt = buffer.indexOf('\n\n')
          while (splitAt >= 0) {
            const chunk = buffer.slice(0, splitAt)
            buffer = buffer.slice(splitAt + 2)
            splitAt = buffer.indexOf('\n\n')
            let data = ''
            for (const line of chunk.split('\n')) {
              if (line.startsWith('data:')) data += line.slice(5).trim()
            }
            if (!data) continue
            let event: LiveEvent
            try {
              event = JSON.parse(data) as LiveEvent
            } catch {
              continue
            }
            if (event.id) {
              lastId = event.id
              try {
                sessionStorage.setItem(storageKey, String(lastId))
              } catch {
                // Session storage is optional.
              }
            }
            for (const listener of Array.from(listeners.current)) listener(event)
            const toast = eventMessage(event)
            if (toast) pushToast(toast)
          }
        }
      } catch {
        // Reconnect below with a small backoff.
      } finally {
        setConnected(false)
      }
      if (stopped) return
      const wait = Math.min(10000, 1500 * attempt)
      await new Promise((resolve) => window.setTimeout(resolve, wait))
      if (!stopped) void connect()
    }

    void connect()
    return () => {
      stopped = true
      controller?.abort()
    }
  }, [user, isAdmin, pushToast])

  const value = useMemo(
    () => ({ connected, subscribe, toasts, dismissToast }),
    [connected, subscribe, toasts, dismissToast],
  )

  return <LiveContext.Provider value={value}>{children}</LiveContext.Provider>
}

export function useLive() {
  const ctx = useContext(LiveContext)
  if (!ctx) throw new Error('useLive must be used inside LiveUpdatesProvider')
  return ctx
}

// useLiveEvent runs the handler when a matching event arrives. The handler is
// debounced a little so a burst of events only refreshes the screen once.
export function useLiveEvent(handler: (event: LiveEvent) => void, prefix = '') {
  const { subscribe } = useLive()
  const handlerRef = useRef(handler)
  handlerRef.current = handler
  const prefixRef = useRef(prefix)
  prefixRef.current = prefix

  useEffect(() => {
    let timer: number | undefined
    let pending: LiveEvent | null = null
    const unsubscribe = subscribe((event) => {
      if (prefixRef.current && !event.type.startsWith(prefixRef.current)) return
      pending = event
      if (timer) return
      timer = window.setTimeout(() => {
        timer = undefined
        const current = pending
        pending = null
        if (current) handlerRef.current(current)
      }, 200)
    })
    return () => {
      unsubscribe()
      if (timer) window.clearTimeout(timer)
    }
  }, [subscribe])
}

export function LiveToasts() {
  const { toasts, dismissToast } = useLive()
  if (toasts.length === 0) return null
  return (
    <div className="toast-stack" role="status" aria-live="polite">
      {toasts.map((toast) => (
        <div key={toast.id} className={`toast toast-${toast.tone}`}>
          <span>{toast.message}</span>
          <button type="button" className="toast-close" onClick={() => dismissToast(toast.id)} aria-label="Dismiss">
            ×
          </button>
        </div>
      ))}
    </div>
  )
}
