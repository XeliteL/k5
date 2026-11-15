package service

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func sign(t *testing.T, key *rsa.PrivateKey, kid, issuer string, exp time.Time) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": "u-1", "name": "marat", "iss": issuer, "exp": exp.Unix(),
	})
	tok.Header["kid"] = kid
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerifier(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer jwks.Close()

	v := NewVerifier(jwks.URL, "potok-auth")
	ctx := context.Background()
	future := time.Now().Add(time.Minute)

	id, err := v.Verify(ctx, sign(t, key, "k1", "potok-auth", future))
	if err != nil || id.UserID != "u-1" || id.Name != "marat" {
		t.Fatalf("валидный токен: %+v, %v", id, err)
	}
	bad := map[string]string{
		"просрочен":       sign(t, key, "k1", "potok-auth", time.Now().Add(-time.Minute)),
		"чужой издатель":  sign(t, key, "k1", "someone-else", future),
		"чужая подпись":   sign(t, other, "k1", "potok-auth", future),
		"неизвестный kid": sign(t, key, "k2", "potok-auth", future),
		"мусор":           "not-a-jwt",
	}
	for name, token := range bad {
		if _, err := v.Verify(ctx, token); err == nil {
			t.Errorf("%s: токен принят", name)
		}
	}
}

func TestRateLimiter(t *testing.T) {
	l := NewRateLimiter(1, 2)
	if !l.Allow("a") || !l.Allow("a") {
		t.Fatal("burst из двух запросов должен пройти")
	}
	if l.Allow("a") {
		t.Fatal("третий запрос должен быть отклонён")
	}
	if !l.Allow("b") {
		t.Fatal("лимиты клиентов должны быть независимы")
	}
}
