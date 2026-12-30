package authtoken_test

import (
	"os"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/mike-moseley/redoubt/internal/authtoken"
)

func signWithAudience(t *testing.T, aud ...string) string {
	t.Helper()
	secret := os.Getenv("JWT_SECRET")
	claims := authtoken.Claims{
		AccountID: uuid.New(),
		Username:  "user",
		RegisteredClaims: jwt.RegisteredClaims{
			Audience:  aud,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(10 * time.Minute)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signedToken, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("Error signing token: %v", err)
	}

	return signedToken
}
