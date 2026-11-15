import type { AuthResult, Problem, TokenPair } from './types'

export const API_BASE = '/api/v1'

const STORAGE_KEY = 'potok.tokens'

export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

let tokens: TokenPair | null = readTokens()
const listeners = new Set<() => void>()

function readTokens(): TokenPair | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    return raw ? (JSON.parse(raw) as TokenPair) : null
  } catch {
    return null
  }
}

export function getTokens(): TokenPair | null {
  return tokens
}

export function setTokens(next: TokenPair | null): void {
  tokens = next
  if (next) localStorage.setItem(STORAGE_KEY, JSON.stringify(next))
  else localStorage.removeItem(STORAGE_KEY)
  listeners.forEach((fn) => fn())
}

export function onTokensChange(fn: () => void): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}

const UNAVAILABLE = 'Сервис временно недоступен. Попробуйте ещё раз через минуту.'

export function defaultMessage(status: number): string {
  return status >= 502 && status <= 504 ? UNAVAILABLE : `Ошибка ${status}`
}

export function problemMessage(body: string, status: number): string {
  try {
    const problem = JSON.parse(body) as Problem
    return problem.detail || problem.title || defaultMessage(status)
  } catch {
    return defaultMessage(status)
  }
}

async function toError(res: Response): Promise<ApiError> {
  return new ApiError(res.status, problemMessage(await res.text(), res.status))
}

let refreshing: Promise<boolean> | null = null

export function refreshTokens(): Promise<boolean> {
  refreshing ??= (async () => {
    const current = tokens
    if (!current) return false
    try {
      const res = await fetch(`${API_BASE}/auth/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: current.refresh_token }),
      })
      if (!res.ok) {
        // Сессию сбрасываем только при явном отказе, а не при сетевом сбое.
        if (res.status === 401) setTokens(null)
        return false
      }
      setTokens(((await res.json()) as AuthResult).tokens)
      return true
    } catch {
      return false
    } finally {
      refreshing = null
    }
  })()
  return refreshing
}

interface RequestOptions {
  method?: string
  body?: unknown
  signal?: AbortSignal
}

export async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const send = () => {
    const headers: Record<string, string> = {}
    if (opts.body !== undefined) headers['Content-Type'] = 'application/json'
    if (tokens) headers['Authorization'] = `Bearer ${tokens.access_token}`
    return fetch(API_BASE + path, {
      method: opts.method ?? 'GET',
      headers,
      body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
      signal: opts.signal,
    })
  }

  let res: Response
  try {
    res = await send()
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err
    throw new ApiError(0, UNAVAILABLE)
  }
  // Access-токен мог истечь: один раз обновляем его и повторяем запрос.
  if (res.status === 401 && tokens && (await refreshTokens())) {
    res = await send()
  }
  if (!res.ok) throw await toError(res)
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}
