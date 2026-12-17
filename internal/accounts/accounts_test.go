package accounts_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestSignup(t *testing.T) {
	reset(t)
	body, signupResp := signup(t)
	if signupResp.Username != body.Username {
		t.Fatalf("Error signing up: have %v, want %v", signupResp.Username, body.Username)
	}
	if signupResp.ID == uuid.Nil {
		t.Fatal("Error signing up: ID is nil UUID")
	}
	if signupResp.CreatedAt.IsZero() {
		t.Fatal("Error signing up: CreatedAt is zero time")
	}
}

func TestSignupDuplicate(t *testing.T) {
	reset(t)
	body, _ := signup(t)
	signupRec := doJSON(t, http.MethodPost, "/accounts", body)
	checkError(t, signupRec, http.StatusConflict, "username taken")

	body.Username = "Mike"
	signupRec = doJSON(t, http.MethodPost, "/accounts", body)
	checkError(t, signupRec, http.StatusConflict, "username taken")
}
