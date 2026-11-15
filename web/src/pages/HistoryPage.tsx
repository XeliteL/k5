import { videosApi } from '../api'
import { VideoCard, VideoGrid } from '../components/VideoCard'
import { useAsync } from '../lib/useAsync'

export function HistoryPage() {
  const { data, error, loading } = useAsync((signal) => videosApi.history({ limit: 50 }, signal), [])

  return (
    <>
      <h1 className="page-title">История просмотров</h1>
      {error && <p className="alert">{error}</p>}
      {loading && !data && <p className="empty">Загрузка…</p>}
      {data && data.items.length === 0 && <p className="empty">Вы ещё ничего не смотрели.</p>}
      <VideoGrid>
        {data?.items.map(({ video, position_sec }) => {
          const finished = video.duration_sec > 0 && position_sec >= video.duration_sec - 5
          return (
            <VideoCard
              key={video.id}
              video={video}
              to={finished || position_sec < 5 ? `/watch/${video.id}` : `/watch/${video.id}?t=${position_sec}`}
              progress={video.duration_sec > 0 ? position_sec / video.duration_sec : undefined}
            />
          )
        })}
      </VideoGrid>
    </>
  )
}
