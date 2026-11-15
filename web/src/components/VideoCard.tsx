import { useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { mediaUrl, type Video } from '../api'
import { formatDuration, formatRelative, formatViews } from '../lib/format'
import { PlayIcon } from './icons'
import styles from './VideoCard.module.scss'

interface Props {
  video: Video
  to?: string
  progress?: number
  footer?: ReactNode
}

export function VideoCard({ video, to, progress, footer }: Props) {
  const [thumbFailed, setThumbFailed] = useState(false)
  const ready = video.status === 'ready'

  const preview = (
    <div className={styles.thumb}>
      {ready && !thumbFailed ? (
        <img src={mediaUrl.thumbnail(video.id)} alt="" loading="lazy" onError={() => setThumbFailed(true)} />
      ) : (
        <div className={styles.placeholder}>
          <PlayIcon size={44} />
        </div>
      )}
      {ready && video.duration_sec > 0 && <span className={styles.duration}>{formatDuration(video.duration_sec)}</span>}
      {progress !== undefined && progress > 0 && (
        <div className={styles.progress}>
          <div style={{ width: `${Math.min(100, progress * 100)}%` }} />
        </div>
      )}
    </div>
  )

  return (
    <article className={styles.card}>
      {ready ? <Link to={to ?? `/watch/${video.id}`}>{preview}</Link> : preview}
      <div className={styles.body}>
        <h3 className={styles.title} title={video.title}>
          {ready ? <Link to={to ?? `/watch/${video.id}`}>{video.title}</Link> : video.title}
        </h3>
        <p className={styles.meta}>{video.owner_name}</p>
        <p className={styles.meta}>
          {formatViews(video.views_count)} · {formatRelative(video.published_at ?? video.created_at)}
        </p>
        {footer}
      </div>
    </article>
  )
}

export function VideoGrid({ children }: { children: ReactNode }) {
  return <div className={styles.grid}>{children}</div>
}
