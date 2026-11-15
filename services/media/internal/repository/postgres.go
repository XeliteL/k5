package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"potok/media/internal/model"
	"potok/pkg/apperr"
)

type Postgres struct{ pool *pgxpool.Pool }

func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

func (p *Postgres) CreateAssetAndJob(ctx context.Context, a model.Asset) (string, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if _, err := tx.Exec(ctx,
		`INSERT INTO media_assets (video_id, owner_id, original_key, size_bytes, content_type)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (video_id) DO UPDATE SET original_key = excluded.original_key,
		     size_bytes = excluded.size_bytes, content_type = excluded.content_type,
		     duration_sec = 0, renditions = '{}', updated_at = now()`,
		a.VideoID, a.OwnerID, a.OriginalKey, a.SizeBytes, a.ContentType); err != nil {
		return "", err
	}
	var jobID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO transcode_jobs (video_id) VALUES ($1) RETURNING id::text`, a.VideoID).Scan(&jobID); err != nil {
		return "", err
	}
	return jobID, tx.Commit(ctx)
}

// SKIP LOCKED: воркеры не ждут друг друга и не берут одно задание дважды.
func (p *Postgres) ClaimJob(ctx context.Context, stale time.Duration) (*model.Job, error) {
	var j model.Job
	err := p.pool.QueryRow(ctx,
		`UPDATE transcode_jobs j
		    SET status = 'running', locked_at = now(), attempts = attempts + 1
		  WHERE j.id = (
		        SELECT id FROM transcode_jobs
		         WHERE (status = 'queued' AND run_after <= now())
		            OR (status = 'running' AND locked_at < now() - make_interval(secs => $1))
		         ORDER BY run_after
		         FOR UPDATE SKIP LOCKED
		         LIMIT 1)
		RETURNING j.id::text, j.video_id::text, j.attempts,
		          (SELECT original_key FROM media_assets a WHERE a.video_id = j.video_id)`,
		stale.Seconds()).Scan(&j.ID, &j.VideoID, &j.Attempts, &j.OriginalKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}

func (p *Postgres) CompleteJob(ctx context.Context, jobID string, durationSec int, renditions []string) error {
	_, err := p.pool.Exec(ctx,
		`WITH done AS (
		     UPDATE transcode_jobs SET status = 'done', finished_at = now(), last_error = ''
		      WHERE id = $1 RETURNING video_id)
		 UPDATE media_assets a SET duration_sec = $2, renditions = $3, updated_at = now()
		   FROM done WHERE a.video_id = done.video_id`, jobID, durationSec, renditions)
	return err
}

func (p *Postgres) RetryJob(ctx context.Context, jobID, reason string, delay time.Duration) error {
	_, err := p.pool.Exec(ctx,
		`UPDATE transcode_jobs SET status = 'queued', locked_at = NULL, last_error = $2,
		        run_after = now() + make_interval(secs => $3) WHERE id = $1`,
		jobID, reason, delay.Seconds())
	return err
}

func (p *Postgres) ReleaseJob(ctx context.Context, jobID string) error {
	_, err := p.pool.Exec(ctx,
		`UPDATE transcode_jobs SET status = 'queued', locked_at = NULL,
		        attempts = greatest(attempts - 1, 0) WHERE id = $1 AND status = 'running'`, jobID)
	return err
}

func (p *Postgres) FailJob(ctx context.Context, jobID, reason string) error {
	_, err := p.pool.Exec(ctx,
		`UPDATE transcode_jobs SET status = 'failed', finished_at = now(), last_error = $2 WHERE id = $1`,
		jobID, reason)
	return err
}

func (p *Postgres) AssetByVideo(ctx context.Context, videoID string) (model.Asset, error) {
	var a model.Asset
	err := p.pool.QueryRow(ctx,
		`SELECT video_id::text, owner_id::text, original_key, size_bytes, content_type,
		        duration_sec, renditions, created_at
		   FROM media_assets WHERE video_id = $1`, videoID).
		Scan(&a.VideoID, &a.OwnerID, &a.OriginalKey, &a.SizeBytes, &a.ContentType,
			&a.DurationSec, &a.Renditions, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, apperr.NotFound("медиафайл не найден")
	}
	return a, err
}

func (p *Postgres) DeleteAsset(ctx context.Context, videoID string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM media_assets WHERE video_id = $1`, videoID)
	return err
}
