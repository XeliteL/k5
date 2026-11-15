package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"potok/auth/internal/model"
	"potok/pkg/apperr"
)

type fakeRepo struct {
	users  map[string]model.User
	tokens map[string]model.RefreshToken
	seq    int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{users: map[string]model.User{}, tokens: map[string]model.RefreshToken{}}
}

func (f *fakeRepo) CreateUser(_ context.Context, email, username, hash string) (model.User, error) {
	for _, u := range f.users {
		if strings.EqualFold(u.Email, email) {
			return model.User{}, apperr.Conflict("пользователь с таким e-mail уже зарегистрирован")
		}
	}
	f.seq++
	u := model.User{ID: "user-" + string(rune('0'+f.seq)), Email: email, Username: username, PasswordHash: hash}
	f.users[u.ID] = u
	return u, nil
}

func (f *fakeRepo) UserByEmail(_ context.Context, email string) (model.User, error) {
	for _, u := range f.users {
		if strings.EqualFold(u.Email, email) {
			return u, nil
		}
	}
	return model.User{}, apperr.NotFound("пользователь не найден")
}

func (f *fakeRepo) UserByID(_ context.Context, id string) (model.User, error) {
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return model.User{}, apperr.NotFound("пользователь не найден")
}

func (f *fakeRepo) SaveRefreshToken(_ context.Context, userID string, hash []byte, exp time.Time) error {
	f.tokens[string(hash)] = model.RefreshToken{UserID: userID, TokenHash: hash, ExpiresAt: exp}
	return nil
}

func (f *fakeRepo) ConsumeRefreshToken(_ context.Context, hash []byte) (string, error) {
	t, ok := f.tokens[string(hash)]
	if !ok || t.RevokedAt != nil || time.Now().After(t.ExpiresAt) {
		return "", apperr.Unauthorized("refresh-токен недействителен")
	}
	now := time.Now()
	t.RevokedAt = &now
	f.tokens[string(hash)] = t
	return t.UserID, nil
}

func newTestService(t *testing.T) (*Service, *fakeRepo) {
	t.Helper()
	issuer, ephemeral, err := NewTokenIssuer(nil, "potok-auth", 15*time.Minute)
	if err != nil || !ephemeral {
		t.Fatalf("NewTokenIssuer: %v (ephemeral=%v)", err, ephemeral)
	}
	repo := newFakeRepo()
	svc := New(repo, issuer, time.Hour)
	svc.bcryptCost = bcrypt.MinCost
	return svc, repo
}

var validInput = RegisterInput{Email: "user@example.com", Username: "марат_01", Password: "correct-horse"}

func TestRegisterIssuesVerifiableToken(t *testing.T) {
	svc, repo := newTestService(t)
	res, err := svc.Register(context.Background(), validInput)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if repo.users[res.User.ID].PasswordHash == validInput.Password {
		t.Fatal("пароль сохранён в открытом виде")
	}

	var claims Claims
	tok, err := jwt.ParseWithClaims(res.Tokens.AccessToken, &claims, func(*jwt.Token) (any, error) {
		return &svc.tokens.key.PublicKey, nil
	}, jwt.WithValidMethods([]string{"RS256"}))
	if err != nil || !tok.Valid {
		t.Fatalf("токен не проходит проверку: %v", err)
	}
	if claims.Subject != res.User.ID || claims.Name != validInput.Username {
		t.Fatalf("неверные claims: %+v", claims)
	}
	if tok.Header["kid"] != svc.JWKS().Keys[0].Kid {
		t.Fatal("kid токена не совпадает с JWKS")
	}
}

func TestRegisterValidation(t *testing.T) {
	svc, _ := newTestService(t)
	cases := map[string]RegisterInput{
		"e-mail":   {Email: "not-an-email", Username: "user", Password: "correct-horse"},
		"username": {Email: "a@b.co", Username: "x", Password: "correct-horse"},
		"password": {Email: "a@b.co", Username: "user", Password: "short"},
	}
	for name, in := range cases {
		if _, err := svc.Register(context.Background(), in); !apperr.Is(err, apperr.KindInvalid) {
			t.Errorf("%s: ожидалась ошибка валидации, получено %v", name, err)
		}
	}
}

func TestRegisterDuplicateEmail(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.Register(context.Background(), validInput); err != nil {
		t.Fatal(err)
	}
	dup := validInput
	dup.Email = "USER@example.com"
	dup.Username = "other"
	if _, err := svc.Register(context.Background(), dup); !apperr.Is(err, apperr.KindConflict) {
		t.Fatalf("ожидался конфликт, получено %v", err)
	}
}

func TestLogin(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.Register(context.Background(), validInput); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(context.Background(), LoginInput{Email: validInput.Email, Password: validInput.Password}); err != nil {
		t.Fatalf("Login: %v", err)
	}
	for _, in := range []LoginInput{
		{Email: validInput.Email, Password: "wrong-password"},
		{Email: "nobody@example.com", Password: validInput.Password},
	} {
		if _, err := svc.Login(context.Background(), in); !apperr.Is(err, apperr.KindUnauthorized) {
			t.Errorf("ожидалась 401 для %+v, получено %v", in, err)
		}
	}
}

func TestRefreshRotatesToken(t *testing.T) {
	svc, _ := newTestService(t)
	res, err := svc.Register(context.Background(), validInput)
	if err != nil {
		t.Fatal(err)
	}
	next, err := svc.Refresh(context.Background(), res.Tokens.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if next.Tokens.RefreshToken == res.Tokens.RefreshToken {
		t.Fatal("refresh-токен не был заменён")
	}
	if _, err := svc.Refresh(context.Background(), res.Tokens.RefreshToken); !apperr.Is(err, apperr.KindUnauthorized) {
		t.Fatalf("повторное использование токена должно отклоняться, получено %v", err)
	}
}

func TestLogoutRevokesToken(t *testing.T) {
	svc, _ := newTestService(t)
	res, _ := svc.Register(context.Background(), validInput)
	if err := svc.Logout(context.Background(), res.Tokens.RefreshToken); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if err := svc.Logout(context.Background(), res.Tokens.RefreshToken); err != nil {
		t.Fatalf("повторный Logout должен быть идемпотентным: %v", err)
	}
	if _, err := svc.Refresh(context.Background(), res.Tokens.RefreshToken); !apperr.Is(err, apperr.KindUnauthorized) {
		t.Fatalf("отозванный токен принят: %v", err)
	}
}
