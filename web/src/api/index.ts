import { API_BASE, ApiError, getTokens, problemMessage, refreshTokens, request } from './client'
import type { AuthResult, HistoryItem, LikeResult, Page, UploadResult, User, Video } from './types'

export const authApi = {
  register: (email: string, username: string, password: string) =>
    request<AuthResult>('/auth/register', { method: 'POST', body: { email, username, password } }),
  login: (email: string, password: string) =>
    request<AuthResult>('/auth/login', { method: 'POST', body: { email, password } }),
  logout: (refreshToken: string) =>
    request<void>('/auth/logout', { method: 'POST', body: { refresh_token: refreshToken } }),
  me: (signal?: AbortSignal) => request<User>('/auth/me', { signal }),
}

interface ListParams {
  q?: string
  ownerId?: string
  limit?: number
  offset?: number
}

function query(params: Record<string, string | number | undefined>): string {
  const sp = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') sp.set(key, String(value))
  }
  const s = sp.toString()
  return s ? `?${s}` : ''
}

export const videosApi = {
  list: (p: ListParams = {}, signal?: AbortSignal) =>
    request<Page<Video>>(`/videos${query({ q: p.q, owner_id: p.ownerId, limit: p.limit, offset: p.offset })}`, { signal }),
  get: (id: string, signal?: AbortSignal) => request<Video>(`/videos/${id}`, { signal }),
  create: (title: string, description: string) =>
    request<Video>('/videos', { method: 'POST', body: { title, description } }),
  update: (id: string, patch: { title?: string; description?: string }) =>
    request<Video>(`/videos/${id}`, { method: 'PATCH', body: patch }),
  remove: (id: string) => request<void>(`/videos/${id}`, { method: 'DELETE' }),
  view: (id: string) => request<void>(`/videos/${id}/view`, { method: 'POST' }),
  like: (id: string, liked: boolean) =>
    request<LikeResult>(`/videos/${id}/like`, { method: liked ? 'PUT' : 'DELETE' }),
  mine: (p: ListParams = {}, signal?: AbortSignal) =>
    request<Page<Video>>(`/me/videos${query({ limit: p.limit, offset: p.offset })}`, { signal }),
  history: (p: ListParams = {}, signal?: AbortSignal) =>
    request<Page<HistoryItem>>(`/me/history${query({ limit: p.limit, offset: p.offset })}`, { signal }),
  saveProgress: (id: string, positionSec: number) =>
    request<void>(`/me/history/${id}`, { method: 'PUT', body: { position_sec: Math.floor(positionSec) } }),
}

export const mediaUrl = {
  master: (videoId: string) => `${API_BASE}/media/${videoId}/master.m3u8`,
  thumbnail: (videoId: string) => `${API_BASE}/media/${videoId}/thumb.jpg`,
}

export async function uploadVideoFile(
  videoId: string,
  file: File,
  onProgress: (fraction: number) => void,
  signal?: AbortSignal,
): Promise<UploadResult> {
  const attempt = () =>
    new Promise<UploadResult>((resolve, reject) => {
      const xhr = new XMLHttpRequest()
      xhr.open('POST', `${API_BASE}/media/uploads/${videoId}`)
      const tokens = getTokens()
      if (tokens) xhr.setRequestHeader('Authorization', `Bearer ${tokens.access_token}`)
      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable) onProgress(e.loaded / e.total)
      }
      xhr.onload = () => {
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(JSON.parse(xhr.responseText) as UploadResult)
          return
        }
        reject(new ApiError(xhr.status, problemMessage(xhr.responseText, xhr.status)))
      }
      xhr.onerror = () => reject(new ApiError(0, 'Сбой сети при загрузке файла'))
      xhr.onabort = () => reject(new DOMException('Загрузка отменена', 'AbortError'))
      signal?.addEventListener('abort', () => xhr.abort(), { once: true })

      const form = new FormData()
      form.append('file', file)
      xhr.send(form)
    })

  try {
    return await attempt()
  } catch (err) {
    if (err instanceof ApiError && err.status === 401 && (await refreshTokens())) {
      return attempt()
    }
    throw err
  }
}

export { ApiError }
export type * from './types'
