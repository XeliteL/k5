import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { uploadVideoFile, videosApi } from '../api'
import { errorMessage, formatBytes } from '../lib/format'
import styles from './Form.module.scss'

export function UploadPage() {
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const existingId = params.get('video')

  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [progress, setProgress] = useState<number | null>(null)
  const [error, setError] = useState<string | null>(null)
  const createdId = useRef<string | null>(null)
  const abort = useRef<AbortController | null>(null)

  useEffect(() => () => abort.current?.abort(), [])

  const uploading = progress !== null

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (!file) return
    setError(null)
    setProgress(0)
    abort.current = new AbortController()
    try {
      let videoId = existingId ?? createdId.current
      if (!videoId) {
        const video = await videosApi.create(title.trim(), description.trim())
        videoId = createdId.current = video.id
      }
      await uploadVideoFile(videoId, file, setProgress, abort.current.signal)
      navigate('/my')
    } catch (err) {
      if (!(err instanceof DOMException && err.name === 'AbortError')) setError(errorMessage(err))
      setProgress(null)
    }
  }

  return (
    <form className={`${styles.form} ${styles.wide}`} onSubmit={(e) => void onSubmit(e)}>
      <h1 className="page-title">{existingId ? 'Повторная загрузка файла' : 'Загрузка видео'}</h1>
      {error && <p className="alert">{error}</p>}

      {!existingId && (
        <>
          <div className="field">
            <label htmlFor="title">Название</label>
            <input
              id="title"
              required
              maxLength={120}
              disabled={uploading}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
          </div>
          <div className="field">
            <label htmlFor="description">Описание</label>
            <textarea
              id="description"
              maxLength={5000}
              disabled={uploading}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>
        </>
      )}

      <label className={styles.file}>
        <input
          type="file"
          accept="video/*"
          required
          disabled={uploading}
          onChange={(e) => setFile(e.target.files?.[0] ?? null)}
        />
        {file ? (
          <>
            <strong>{file.name}</strong>
            {formatBytes(file.size)}
          </>
        ) : (
          'Выберите видеофайл (MP4, WebM, MOV)'
        )}
      </label>

      {uploading && (
        <>
          <div className={styles.progress} role="progressbar" aria-valuenow={Math.round(progress * 100)} aria-valuemin={0} aria-valuemax={100}>
            <div style={{ width: `${progress * 100}%` }} />
          </div>
          <p className={styles.hint}>
            {progress < 1 ? `Загружено ${Math.round(progress * 100)}%` : 'Файл отправлен, сервер сохраняет его…'}
          </p>
        </>
      )}

      <div className={styles.actions}>
        <button type="submit" className="btn" disabled={uploading || !file}>
          {uploading ? 'Загрузка…' : 'Загрузить'}
        </button>
        {uploading && (
          <button type="button" className="btn btn--ghost" onClick={() => abort.current?.abort()}>
            Отменить
          </button>
        )}
      </div>
    </form>
  )
}
