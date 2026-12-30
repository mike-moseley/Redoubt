package authtoken_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/mike-moseley/redoubt/internal/authtoken"
)

func TestWrongAudience(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret")
	token := signWithAudience(t, "redoubt-users")
	_, err := authtoken.Verify(token)
	if !errors.Is(err, jwt.ErrTokenInvalidAudience) {
		t.Errorf("Verify error: have '%v', want '%v'", err, jwt.ErrTokenInvalidAudience)
	}
}

func TestNoAudience(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret")
	token := signWithAudience(t)
	_, err := authtoken.Verify(token)
	if !errors.Is(err, jwt.ErrTokenRequiredClaimMissing) {
		t.Errorf("Verify error: have '%v', want '%v'", err, jwt.ErrTokenRequiredClaimMissing)
	}
}

func TestRoundTrip(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret")
	accountID := uuid.New()
	token, _, err := authtoken.Issue(accountID, "mike", 10*time.Minute)
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	claims, err := authtoken.Verify(token)
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if claims.Username != "mike" {
		t.Errorf("username = %q, wanted %q", claims.Username, "mike")
	}
	if claims.AccountID != accountID {
		t.Errorf("account ID mismatch: have %v, want %v", claims.AccountID, accountID)
	}
}

func TestTamper(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-tamper")
	token, _, err := authtoken.Issue(uuid.New(), "doink", 10*time.Minute)
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	parts := strings.Split(token, ".")
	b := []byte(parts[2])
	if b[0] == 'A' {
		b[0] = 'B'
	} else {
		b[0] = 'A'
	}
	parts[2] = string(b)
	tampered := strings.Join(parts, ".")

	_, err = authtoken.Verify(tampered)
	if !errors.Is(err, jwt.ErrSignatureInvalid) {
		t.Fatalf("Expected error `jwt.ErrSignatureInvalid`, got `%v`", err)
	}
	if err == nil {
		t.Fatal("Verify passed, should have failed.")
	}
}

func TestExpired(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-time")
	token, _, err := authtoken.Issue(uuid.New(), "zoink", -1*time.Minute)
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	_, err = authtoken.Verify(token)
	if !errors.Is(err, jwt.ErrTokenExpired) {
		t.Fatalf("Expected error `jwt.ErrTokenExpired`, got `%v`", err)
	}
	if err == nil {
		t.Fatal("Verify passed, should have failed.")
	}

}
