import { useCallback, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { mediaUrl, videosApi } from '../api'
import { useAuth } from '../auth/AuthContext'
import { HeartIcon } from '../components/icons'
import { Player } from '../components/Player'
import { errorMessage, formatRelative, formatViews } from '../lib/format'
import { useAsync } from '../lib/useAsync'
import styles from './WatchPage.module.scss'

const STATUS_TEXT = {
  draft: 'Файл видео ещё не загружен.',
  processing: 'Видео обрабатывается. Страница обновится, когда оно будет готово.',
  failed: 'Не удалось обработать видео. Загрузите файл заново.',
  ready: '',
} as const

export function WatchPage() {
  const { id = '' } = useParams()
  const [params] = useSearchParams()
  const startAt = Number(params.get('t')) || 0
  const { user } = useAuth()
  const navigate = useNavigate()

  const { data: video, error, loading, setData } = useAsync((signal) => videosApi.get(id, signal), [id, user?.id])
  const [likeError, setLikeError] = useState<string | null>(null)
  const [likePending, setLikePending] = useState(false)

  const onFirstPlay = useCallback(() => {
    videosApi
      .view(id)
      .then(() => setData((v) => (v ? { ...v, views_count: v.views_count + 1 } : v)))
      .catch(() => undefined)
  }, [id, setData])

  const onProgress = useCallback(
    (positionSec: number) => {
      if (user) videosApi.saveProgress(id, positionSec).catch(() => undefined)
    },
    [id, user],
  )

  const toggleLike = async () => {
    if (!video) return
    if (!user) {
      navigate('/login', { state: { from: `/watch/${id}` } })
      return
    }
    setLikePending(true)
    setLikeError(null)
    try {
      const res = await videosApi.like(id, !video.liked_by_me)
      setData((v) => (v ? { ...v, liked_by_me: res.liked, likes_count: res.likes_count } : v))
    } catch (err) {
      setLikeError(errorMessage(err))
    } finally {
      setLikePending(false)
    }
  }

  if (loading && !video) return <p className="empty">Загрузка…</p>
  if (error || !video) return <p className="alert">{error ?? 'Видео не найдено'}</p>

  return (
    <div className={styles.page}>
      {video.status === 'ready' ? (
        <Player
          src={mediaUrl.master(video.id)}
          poster={mediaUrl.thumbnail(video.id)}
          startAt={startAt}
          onFirstPlay={onFirstPlay}
          onProgress={onProgress}
        />
      ) : (
        <div className={styles.notReady}>{STATUS_TEXT[video.status]}</div>
      )}

      <h1 className={styles.title}>{video.title}</h1>
      <div className={styles.bar}>
        <div>
          <Link to={`/?owner=${video.owner_id}`} className={styles.author}>
            {video.owner_name}
          </Link>
          <p className={styles.meta}>
            {formatViews(video.views_count)} · {formatRelative(video.published_at ?? video.created_at)}
          </p>
        </div>
        {video.status === 'ready' && (
          <button
            type="button"
            className={video.liked_by_me ? 'btn btn--active' : 'btn btn--ghost'}
            aria-pressed={Boolean(video.liked_by_me)}
            aria-label={video.liked_by_me ? 'Убрать отметку «нравится»' : 'Нравится'}
            disabled={likePending}
            onClick={() => void toggleLike()}
          >
            <HeartIcon filled={Boolean(video.liked_by_me)} /> {video.likes_count}
          </button>
        )}
      </div>
      {likeError && <p className="alert">{likeError}</p>}
      {video.description && <p className={styles.description}>{video.description}</p>}
    </div>
  )
}
