import Hls from 'hls.js'
import { useEffect, useRef, useState } from 'react'
import styles from './Player.module.scss'

interface Props {
  src: string
  poster?: string
  startAt?: number
  onFirstPlay?: () => void
  onProgress?: (positionSec: number) => void
}

interface Quality {
  index: number
  label: string
}

const PROGRESS_INTERVAL_MS = 10_000

export function Player({ src, poster, startAt = 0, onFirstPlay, onProgress }: Props) {
  const videoRef = useRef<HTMLVideoElement>(null)
  const hlsRef = useRef<Hls | null>(null)
  const [qualities, setQualities] = useState<Quality[]>([])
  const [selected, setSelected] = useState(-1)
  const [current, setCurrent] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  // Колбэки читаются через ref, чтобы их смена не пересоздавала плеер.
  const callbacks = useRef({ onFirstPlay, onProgress })
  useEffect(() => {
    callbacks.current = { onFirstPlay, onProgress }
  })

  useEffect(() => {
    const video = videoRef.current
    if (!video) return
    setError(null)
    setQualities([])
    setSelected(-1)
    setCurrent(null)

    let hls: Hls | null = null
    if (Hls.isSupported()) {
      hls = new Hls({ startPosition: startAt > 0 ? startAt : -1 })
      hlsRef.current = hls
      hls.on(Hls.Events.MANIFEST_PARSED, (_event, data) => {
        setQualities([
          { index: -1, label: 'Авто' },
          ...data.levels.map((level, index) => ({ index, label: `${level.height}p` })).reverse(),
        ])
      })
      hls.on(Hls.Events.LEVEL_SWITCHED, (_event, data) => {
        const level = hls?.levels[data.level]
        if (level) setCurrent(`${level.height}p`)
      })
      hls.on(Hls.Events.ERROR, (_event, data) => {
        if (!data.fatal || !hls) return
        // Сетевые и медиаошибки hls.js умеет восстанавливать; остальное — фатально.
        if (data.type === Hls.ErrorTypes.NETWORK_ERROR && data.details !== Hls.ErrorDetails.MANIFEST_LOAD_ERROR) {
          hls.startLoad()
        } else if (data.type === Hls.ErrorTypes.MEDIA_ERROR) {
          hls.recoverMediaError()
        } else {
          setError('Не удалось загрузить видео')
          hls.destroy()
        }
      })
      hls.loadSource(src)
      hls.attachMedia(video)
    } else if (video.canPlayType('application/vnd.apple.mpegurl')) {
      // Safari воспроизводит HLS без библиотеки.
      video.src = src
      if (startAt > 0) {
        video.addEventListener('loadedmetadata', () => (video.currentTime = startAt), { once: true })
      }
    } else {
      setError('Браузер не поддерживает воспроизведение HLS')
    }

    let played = false
    const onPlay = () => {
      if (played) return
      played = true
      callbacks.current.onFirstPlay?.()
    }
    const report = () => {
      if (played && video.currentTime > 0) callbacks.current.onProgress?.(video.currentTime)
    }
    video.addEventListener('play', onPlay)
    video.addEventListener('pause', report)
    const timer = window.setInterval(() => {
      if (!video.paused) report()
    }, PROGRESS_INTERVAL_MS)

    return () => {
      report()
      window.clearInterval(timer)
      video.removeEventListener('play', onPlay)
      video.removeEventListener('pause', report)
      hls?.destroy()
      hlsRef.current = null
      video.removeAttribute('src')
      video.load()
    }
  }, [src, startAt])

  const chooseQuality = (index: number) => {
    setSelected(index)
    if (hlsRef.current) hlsRef.current.currentLevel = index
  }

  return (
    <div className={styles.wrapper}>
      <div className={styles.frame}>
        <video ref={videoRef} className={styles.video} poster={poster} controls playsInline />
        {error && <div className={styles.error}>{error}</div>}
      </div>
      {qualities.length > 2 && (
        <div className={styles.qualities} role="group" aria-label="Качество видео">
          <span className={styles.qualityLabel}>Качество:</span>
          {qualities.map((q) => (
            <button
              key={q.index}
              type="button"
              className={q.index === selected ? `${styles.quality} ${styles.qualityActive}` : styles.quality}
              aria-pressed={q.index === selected}
              onClick={() => chooseQuality(q.index)}
            >
              {q.index === -1 && selected === -1 && current ? `Авто (${current})` : q.label}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
