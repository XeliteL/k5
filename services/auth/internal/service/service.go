package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"potok/auth/internal/model"
	"potok/pkg/apperr"
)

type Repository interface {
	CreateUser(ctx context.Context, email, username, passwordHash string) (model.User, error)
	UserByEmail(ctx context.Context, email string) (model.User, error)
	UserByID(ctx context.Context, id string) (model.User, error)
	SaveRefreshToken(ctx context.Context, userID string, hash []byte, expiresAt time.Time) error
	ConsumeRefreshToken(ctx context.Context, hash []byte) (string, error)
}

type Service struct {
	repo       Repository
	tokens     *TokenIssuer
	refreshTTL time.Duration
	bcryptCost int
	now        func() time.Time
}

func New(repo Repository, tokens *TokenIssuer, refreshTTL time.Duration) *Service {
	return &Service{repo: repo, tokens: tokens, refreshTTL: refreshTTL, bcryptCost: bcrypt.DefaultCost, now: time.Now}
}

var usernameRe = regexp.MustCompile(`^[\p{L}\p{N}_.-]{3,32}$`)

type RegisterInput struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (model.AuthResult, error) {
	email := strings.TrimSpace(in.Email)
	username := strings.TrimSpace(in.Username)
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 254 {
		return model.AuthResult{}, apperr.Invalid("некорректный e-mail")
	}
	if !usernameRe.MatchString(username) {
		return model.AuthResult{}, apperr.Invalid("имя пользователя: 3–32 символа (буквы, цифры, _ . -)")
	}
	if n := utf8.RuneCountInString(in.Password); n < 8 || len(in.Password) > 72 {
		return model.AuthResult{}, apperr.Invalid("пароль: от 8 символов и не длиннее 72 байт")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), s.bcryptCost)
	if err != nil {
		return model.AuthResult{}, err
	}
	u, err := s.repo.CreateUser(ctx, email, username, string(hash))
	if err != nil {
		return model.AuthResult{}, err
	}
	return s.issue(ctx, u)
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Service) Login(ctx context.Context, in LoginInput) (model.AuthResult, error) {
	const badCreds = "неверный e-mail или пароль"
	u, err := s.repo.UserByEmail(ctx, strings.TrimSpace(in.Email))
	if err != nil {
		if apperr.Is(err, apperr.KindNotFound) {
			return model.AuthResult{}, apperr.Unauthorized(badCreds)
		}
		return model.AuthResult{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password)) != nil {
		return model.AuthResult{}, apperr.Unauthorized(badCreds)
	}
	return s.issue(ctx, u)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (model.AuthResult, error) {
	if refreshToken == "" {
		return model.AuthResult{}, apperr.Unauthorized("refresh-токен недействителен")
	}
	userID, err := s.repo.ConsumeRefreshToken(ctx, hashToken(refreshToken))
	if err != nil {
		return model.AuthResult{}, err
	}
	u, err := s.repo.UserByID(ctx, userID)
	if err != nil {
		return model.AuthResult{}, apperr.Unauthorized("refresh-токен недействителен")
	}
	return s.issue(ctx, u)
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	_, err := s.repo.ConsumeRefreshToken(ctx, hashToken(refreshToken))
	if apperr.Is(err, apperr.KindUnauthorized) {
		return nil
	}
	return err
}

func (s *Service) Me(ctx context.Context, userID string) (model.User, error) {
	return s.repo.UserByID(ctx, userID)
}

func (s *Service) JWKS() JWKS { return s.tokens.JWKS() }

func (s *Service) issue(ctx context.Context, u model.User) (model.AuthResult, error) {
	now := s.now()
	access, err := s.tokens.Issue(u, now)
	if err != nil {
		return model.AuthResult{}, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return model.AuthResult{}, err
	}
	refresh := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.repo.SaveRefreshToken(ctx, u.ID, hashToken(refresh), now.Add(s.refreshTTL)); err != nil {
		return model.AuthResult{}, err
	}
	return model.AuthResult{User: u, Tokens: model.TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.tokens.TTL().Seconds()),
	}}, nil
}

// hashToken: в БД хранится только SHA-256 от refresh-токена.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
