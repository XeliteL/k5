package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"potok/auth/internal/model"
	"potok/pkg/apperr"
)

type Postgres struct{ pool *pgxpool.Pool }

func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

const userCols = `id::text, email, username, password_hash, created_at`

func scanUser(row pgx.Row) (model.User, error) {
	var u model.User
	err := row.Scan(&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, apperr.NotFound("пользователь не найден")
	}
	return u, err
}

func (p *Postgres) CreateUser(ctx context.Context, email, username, passwordHash string) (model.User, error) {
	u, err := scanUser(p.pool.QueryRow(ctx,
		`INSERT INTO users (email, username, password_hash) VALUES ($1, $2, $3) RETURNING `+userCols,
		email, username, passwordHash))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if pgErr.ConstraintName == "users_username_uq" {
			return u, apperr.Conflict("имя пользователя уже занято")
		}
		return u, apperr.Conflict("пользователь с таким e-mail уже зарегистрирован")
	}
	return u, err
}

func (p *Postgres) UserByEmail(ctx context.Context, email string) (model.User, error) {
	return scanUser(p.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE lower(email) = lower($1)`, email))
}

func (p *Postgres) UserByID(ctx context.Context, id string) (model.User, error) {
	return scanUser(p.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

func (p *Postgres) SaveRefreshToken(ctx context.Context, userID string, hash []byte, expiresAt time.Time) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`, userID, hash, expiresAt)
	return err
}

func (p *Postgres) ConsumeRefreshToken(ctx context.Context, hash []byte) (string, error) {
	var userID string
	err := p.pool.QueryRow(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		  WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()
		  RETURNING user_id::text`, hash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.Unauthorized("refresh-токен недействителен")
	}
	return userID, err
}

func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }
