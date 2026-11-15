package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"potok/catalog/internal/model"
	"potok/pkg/apperr"
)

type Postgres struct{ pool *pgxpool.Pool }

func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

const videoCols = `v.id::text, v.owner_id::text, v.owner_name, v.title, v.description, v.status::text,
	v.duration_sec, v.views_count, v.likes_count, v.created_at, v.published_at`

func videoDest(v *model.Video) []any {
	return []any{&v.ID, &v.OwnerID, &v.OwnerName, &v.Title, &v.Description, &v.Status,
		&v.DurationSec, &v.ViewsCount, &v.LikesCount, &v.CreatedAt, &v.PublishedAt}
}

func scanVideo(row pgx.Row) (model.Video, error) {
	var v model.Video
	err := row.Scan(videoDest(&v)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, apperr.NotFound("видео не найдено")
	}
	return v, err
}

func (p *Postgres) CreateVideo(ctx context.Context, ownerID, ownerName, title, description string) (model.Video, error) {
	return scanVideo(p.pool.QueryRow(ctx,
		`INSERT INTO videos AS v (owner_id, owner_name, title, description)
		 VALUES ($1, $2, $3, $4) RETURNING `+videoCols,
		ownerID, ownerName, title, description))
}

func (p *Postgres) VideoByID(ctx context.Context, id string) (model.Video, error) {
	return scanVideo(p.pool.QueryRow(ctx, `SELECT `+videoCols+` FROM videos v WHERE v.id = $1`, id))
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (p *Postgres) ListVideos(ctx context.Context, f model.VideoFilter) ([]model.Video, int, error) {
	const where = `
		WHERE ($1 = '' OR v.search @@ plainto_tsquery('russian', $1) OR v.title ILIKE '%' || $2 || '%')
		  AND ($3 = '' OR v.owner_id = NULLIF($3, '')::uuid)
		  AND (NOT $4 OR v.status = 'ready')`
	args := []any{f.Query, likeEscaper.Replace(f.Query), f.OwnerID, f.OnlyReady}

	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM videos v`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := p.pool.Query(ctx, `SELECT `+videoCols+` FROM videos v`+where+`
		ORDER BY coalesce(v.published_at, v.created_at) DESC, v.id
		LIMIT $5 OFFSET $6`, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.Video, 0, f.Limit)
	for rows.Next() {
		var v model.Video
		if err := rows.Scan(videoDest(&v)...); err != nil {
			return nil, 0, err
		}
		items = append(items, v)
	}
	return items, total, rows.Err()
}

func (p *Postgres) UpdateVideo(ctx context.Context, id string, title, description *string) (model.Video, error) {
	return scanVideo(p.pool.QueryRow(ctx,
		`UPDATE videos v SET title = coalesce($2, title), description = coalesce($3, description)
		  WHERE v.id = $1 RETURNING `+videoCols, id, title, description))
}

func (p *Postgres) DeleteVideo(ctx context.Context, id string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM videos WHERE id = $1`, id)
	return err
}

func (p *Postgres) SetStatus(ctx context.Context, id string, from []model.Status, to model.Status, durationSec int) (model.Video, error) {
	fromText := make([]string, len(from))
	for i, s := range from {
		fromText[i] = string(s)
	}
	v, err := scanVideo(p.pool.QueryRow(ctx,
		`UPDATE videos v SET status = $3::video_status,
		        duration_sec = CASE WHEN $4 > 0 THEN $4 ELSE duration_sec END,
		        published_at = CASE WHEN $3 = 'ready' THEN coalesce(published_at, now()) ELSE published_at END
		  WHERE v.id = $1 AND v.status::text = ANY($2) RETURNING `+videoCols,
		id, fromText, string(to), durationSec))
	if apperr.Is(err, apperr.KindNotFound) {
		return v, apperr.Conflict("недопустимая смена статуса на %s", to)
	}
	return v, err
}

func (p *Postgres) IncrementViews(ctx context.Context, id string) error {
	_, err := p.pool.Exec(ctx, `UPDATE videos SET views_count = views_count + 1 WHERE id = $1`, id)
	return err
}

func (p *Postgres) SetLike(ctx context.Context, videoID, userID string, liked bool) (int64, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var delta int64
	if liked {
		tag, err := tx.Exec(ctx,
			`INSERT INTO video_likes (video_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, videoID, userID)
		if err != nil {
			return 0, err
		}
		delta = tag.RowsAffected()
	} else {
		tag, err := tx.Exec(ctx, `DELETE FROM video_likes WHERE video_id = $1 AND user_id = $2`, videoID, userID)
		if err != nil {
			return 0, err
		}
		delta = -tag.RowsAffected()
	}
	var count int64
	if err := tx.QueryRow(ctx,
		`UPDATE videos SET likes_count = likes_count + $2 WHERE id = $1 RETURNING likes_count`,
		videoID, delta).Scan(&count); err != nil {
		return 0, err
	}
	return count, tx.Commit(ctx)
}

func (p *Postgres) IsLiked(ctx context.Context, videoID, userID string) (bool, error) {
	var liked bool
	err := p.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM video_likes WHERE video_id = $1 AND user_id = $2)`, videoID, userID).Scan(&liked)
	return liked, err
}

func (p *Postgres) UpsertHistory(ctx context.Context, userID, videoID string, positionSec int) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO watch_history (user_id, video_id, position_sec) VALUES ($1, $2, $3)
		 ON CONFLICT (user_id, video_id) DO UPDATE SET position_sec = excluded.position_sec, watched_at = now()`,
		userID, videoID, positionSec)
	return err
}

func (p *Postgres) ListHistory(ctx context.Context, userID string, limit, offset int) ([]model.HistoryItem, int, error) {
	var total int
	if err := p.pool.QueryRow(ctx,
		`SELECT count(*) FROM watch_history h JOIN videos v ON v.id = h.video_id
		  WHERE h.user_id = $1 AND v.status = 'ready'`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := p.pool.Query(ctx,
		`SELECT `+videoCols+`, h.position_sec, h.watched_at
		   FROM watch_history h JOIN videos v ON v.id = h.video_id
		  WHERE h.user_id = $1 AND v.status = 'ready'
		  ORDER BY h.watched_at DESC LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.HistoryItem, 0, limit)
	for rows.Next() {
		var it model.HistoryItem
		if err := rows.Scan(append(videoDest(&it.Video), &it.PositionSec, &it.WatchedAt)...); err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
}
