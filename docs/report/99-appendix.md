# ПРИЛОЖЕНИЕ А

Фрагмент контракта OpenAPI сервиса media (файл api/media.yaml)

```
paths:
  /media/uploads/{videoId}:
    post:
      operationId: uploadVideo
      summary: Загрузка исходного файла видео
      security: [{ bearerAuth: [] }]
      requestBody:
        required: true
        content:
          multipart/form-data:
            schema:
              type: object
              required: [file]
              properties:
                file: { type: string, format: binary }
      responses:
        '202':
          description: Файл принят, задание поставлено в очередь
          content:
            application/json:
              schema: { $ref: '#/components/schemas/UploadResult' }
        '400': { $ref: '#/components/responses/Problem' }
        '401': { $ref: '#/components/responses/Problem' }
        '403': { $ref: '#/components/responses/Problem' }
        '409': { description: Файл для этого видео уже загружен }
        '413': { description: Файл превышает допустимый размер }
components:
  schemas:
    UploadResult:
      type: object
      required: [video_id, job_id, size_bytes, status]
      properties:
        video_id: { type: string, format: uuid }
        job_id: { type: string, format: uuid }
        size_bytes: { type: integer, format: int64 }
        status: { type: string, const: processing }
```

# ПРИЛОЖЕНИЕ Б

Выборка задания из очереди транскодирования (файл services/media/internal/repository/postgres.go)

```
// SKIP LOCKED: воркеры не ждут друг друга
// и не берут одно задание дважды.
func (p *Postgres) ClaimJob(ctx context.Context,
	stale time.Duration) (*model.Job, error) {
	var j model.Job
	err := p.pool.QueryRow(ctx, `
	  UPDATE transcode_jobs j
	     SET status = 'running', locked_at = now(),
	         attempts = attempts + 1
	   WHERE j.id = (
	         SELECT id FROM transcode_jobs
	          WHERE (status = 'queued' AND run_after <= now())
	             OR (status = 'running' AND locked_at <
	                 now() - make_interval(secs => $1))
	          ORDER BY run_after
	          FOR UPDATE SKIP LOCKED
	          LIMIT 1)
	  RETURNING j.id::text, j.video_id::text, j.attempts,
	            (SELECT original_key FROM media_assets a
	              WHERE a.video_id = j.video_id)`,
		stale.Seconds()).
		Scan(&j.ID, &j.VideoID, &j.Attempts, &j.OriginalKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}
```
