import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { videosApi, type Video } from '../api'
import { VideoCard, VideoGrid } from '../components/VideoCard'
import { errorMessage } from '../lib/format'
import { useAsync } from '../lib/useAsync'

const PAGE_SIZE = 12

export function HomePage() {
  const [params] = useSearchParams()
  const q = params.get('q') ?? ''
  const ownerId = params.get('owner') ?? ''

  const first = useAsync((signal) => videosApi.list({ q, ownerId, limit: PAGE_SIZE }, signal), [q, ownerId])
  const [more, setMore] = useState<{ key: string; items: Video[] }>({ key: '', items: [] })
  const [loadingMore, setLoadingMore] = useState(false)
  const [moreError, setMoreError] = useState<string | null>(null)

  const key = `${q}|${ownerId}`
  const extra = more.key === key ? more.items : []
  const items = [...(first.data?.items ?? []), ...extra]
  const total = first.data?.total ?? 0

  const loadMore = async () => {
    setLoadingMore(true)
    setMoreError(null)
    try {
      const page = await videosApi.list({ q, ownerId, limit: PAGE_SIZE, offset: items.length })
      // Лента могла сдвинуться, пока пользователь листал: дубликаты отбрасываются.
      const seen = new Set(items.map((v) => v.id))
      setMore({ key, items: [...extra, ...page.items.filter((v) => !seen.has(v.id))] })
    } catch (err) {
      setMoreError(errorMessage(err))
    } finally {
      setLoadingMore(false)
    }
  }

  const title = q ? `Результаты поиска: «${q}»` : ownerId && items[0] ? `Видео автора ${items[0].owner_name}` : 'Новые видео'

  return (
    <>
      <h1 className="page-title">{title}</h1>
      {first.error && <p className="alert">{first.error}</p>}
      {first.loading && !first.data && <p className="empty">Загрузка…</p>}
      {first.data && items.length === 0 && (
        <p className="empty">{q ? 'По запросу ничего не найдено.' : 'Пока нет ни одного видео. Загрузите первое!'}</p>
      )}
      <VideoGrid>
        {items.map((video) => (
          <VideoCard key={video.id} video={video} />
        ))}
      </VideoGrid>
      {moreError && <p className="alert">{moreError}</p>}
      {items.length < total && (
        <div className="center">
          <button type="button" className="btn btn--ghost" onClick={() => void loadMore()} disabled={loadingMore}>
            {loadingMore ? 'Загрузка…' : 'Показать ещё'}
          </button>
        </div>
      )}
    </>
  )
}
