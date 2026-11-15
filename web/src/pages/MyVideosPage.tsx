import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { videosApi, type Video, type VideoStatus } from '../api'
import { VideoCard, VideoGrid } from '../components/VideoCard'
import { errorMessage } from '../lib/format'
import { useAsync } from '../lib/useAsync'
import styles from './MyVideosPage.module.scss'

const STATUS: Record<VideoStatus, { label: string; className: string }> = {
  draft: { label: 'Черновик: файл не загружен', className: styles.muted },
  processing: { label: 'Обрабатывается…', className: styles.warning },
  ready: { label: 'Опубликовано', className: styles.success },
  failed: { label: 'Ошибка обработки', className: styles.danger },
}

const POLL_INTERVAL_MS = 3000

export function MyVideosPage() {
  const { data, error, loading, reload, setData } = useAsync((signal) => videosApi.mine({ limit: 50 }, signal), [])
  const [actionError, setActionError] = useState<string | null>(null)
  const [deleting, setDeleting] = useState<string | null>(null)

  const processing = data?.items.some((v) => v.status === 'processing') ?? false
  useEffect(() => {
    if (!processing) return
    const timer = window.setInterval(reload, POLL_INTERVAL_MS)
    return () => window.clearInterval(timer)
  }, [processing, reload])

  const remove = async (video: Video) => {
    if (!window.confirm(`Удалить видео «${video.title}»? Это действие необратимо.`)) return
    setDeleting(video.id)
    setActionError(null)
    try {
      await videosApi.remove(video.id)
      setData((page) => (page ? { ...page, items: page.items.filter((v) => v.id !== video.id), total: page.total - 1 } : page))
    } catch (err) {
      setActionError(errorMessage(err))
    } finally {
      setDeleting(null)
    }
  }

  return (
    <>
      <h1 className="page-title">Мои видео</h1>
      {(error || actionError) && <p className="alert">{error ?? actionError}</p>}
      {loading && !data && <p className="empty">Загрузка…</p>}
      {data && data.items.length === 0 && (
        <p className="empty">
          У вас пока нет видео. <Link to="/upload">Загрузить первое</Link>
        </p>
      )}
      <VideoGrid>
        {data?.items.map((video) => (
          <VideoCard
            key={video.id}
            video={video}
            footer={
              <div className={styles.footer}>
                <span className={STATUS[video.status].className}>{STATUS[video.status].label}</span>
                <div className={styles.actions}>
                  {(video.status === 'draft' || video.status === 'failed') && (
                    <Link to={`/upload?video=${video.id}`} className="btn btn--ghost">
                      Загрузить файл
                    </Link>
                  )}
                  <button type="button" className="btn btn--danger" disabled={deleting === video.id} onClick={() => void remove(video)}>
                    {deleting === video.id ? 'Удаление…' : 'Удалить'}
                  </button>
                </div>
              </div>
            }
          />
        ))}
      </VideoGrid>
    </>
  )
}
