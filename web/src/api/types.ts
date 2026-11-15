
export interface User {
  id: string
  email: string
  username: string
  created_at: string
}

export interface TokenPair {
  access_token: string
  refresh_token: string
  token_type: string
  expires_in: number
}

export interface AuthResult {
  user: User
  tokens: TokenPair
}

export type VideoStatus = 'draft' | 'processing' | 'ready' | 'failed'

export interface Video {
  id: string
  owner_id: string
  owner_name: string
  title: string
  description: string
  status: VideoStatus
  duration_sec: number
  views_count: number
  likes_count: number
  created_at: string
  published_at?: string
  liked_by_me?: boolean
}

export interface Page<T> {
  items: T[]
  total: number
  limit: number
  offset: number
}

export interface HistoryItem {
  video: Video
  position_sec: number
  watched_at: string
}

export interface LikeResult {
  liked: boolean
  likes_count: number
}

export interface UploadResult {
  video_id: string
  job_id: string
  size_bytes: number
  status: string
}

export interface Problem {
  title: string
  status: number
  detail?: string
}
