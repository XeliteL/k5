import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { authApi, type User } from '../api'
import { getTokens, onTokensChange, setTokens } from '../api/client'

interface AuthState {
  user: User | null
  loading: boolean
  login: (email: string, password: string) => Promise<void>
  register: (email: string, username: string, password: string) => Promise<void>
  logout: () => Promise<void>
}

const AuthContext = createContext<AuthState | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(() => getTokens() !== null)

  useEffect(() => {
    if (!getTokens()) return
    const ctrl = new AbortController()
    authApi
      .me(ctrl.signal)
      .then(setUser)
      .catch(() => {
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false)
      })
    return () => ctrl.abort()
  }, [])

  useEffect(
    () =>
      onTokensChange(() => {
        if (!getTokens()) setUser(null)
      }),
    [],
  )

  const login = useCallback(async (email: string, password: string) => {
    const res = await authApi.login(email, password)
    setTokens(res.tokens)
    setUser(res.user)
  }, [])

  const register = useCallback(async (email: string, username: string, password: string) => {
    const res = await authApi.register(email, username, password)
    setTokens(res.tokens)
    setUser(res.user)
  }, [])

  const logout = useCallback(async () => {
    const tokens = getTokens()
    setTokens(null)
    setUser(null)
    if (tokens) {
      await authApi.logout(tokens.refresh_token).catch(() => undefined)
    }
  }, [])

  const value = useMemo(() => ({ user, loading, login, register, logout }), [user, loading, login, register, logout])
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth вызван вне AuthProvider')
  return ctx
}
