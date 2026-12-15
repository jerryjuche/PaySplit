import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { api, loadTokens, saveTokens, type RegisterInput } from './api'
import type { AuthResponse, User } from './types'

type AuthContextValue = {
  user: User | null
  loading: boolean
  isAdmin: boolean
  login: (email: string, password: string, admin?: boolean) => Promise<AuthResponse>
  register: (input: RegisterInput) => Promise<AuthResponse>
  logout: () => Promise<void>
  refreshUser: () => Promise<User | null>
  setUser: (user: User | null) => void
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)

  const refreshUser = useCallback(async () => {
    if (!loadTokens()) {
      setUser(null)
      return null
    }
    try {
      const res = await api.me()
      setUser(res.user)
      return res.user
    } catch {
      saveTokens(null)
      setUser(null)
      return null
    }
  }, [])

  useEffect(() => {
    let active = true
    ;(async () => {
      if (!loadTokens()) {
        setLoading(false)
        return
      }
      const current = await refreshUser()
      if (active) {
        setUser(current)
        setLoading(false)
      }
    })()
    return () => {
      active = false
    }
  }, [refreshUser])

  const login = useCallback(async (email: string, password: string, admin = false) => {
    const res = admin ? await api.loginAdmin(email, password) : await api.login(email, password)
    saveTokens(res.tokens)
    setUser(res.user)
    return res
  }, [])

  const register = useCallback(async (input: RegisterInput) => {
    const res = await api.register(input)
    saveTokens(res.tokens)
    setUser(res.user)
    return res
  }, [])

  const logout = useCallback(async () => {
    await api.logout()
    saveTokens(null)
    setUser(null)
  }, [])

  const value = useMemo(
    () => ({
      user,
      loading,
      isAdmin: user?.role === 'admin',
      login,
      register,
      logout,
      refreshUser,
      setUser,
    }),
    [user, loading, login, register, logout, refreshUser],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider')
  return ctx
}
