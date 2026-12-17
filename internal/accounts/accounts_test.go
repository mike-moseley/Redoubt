package accounts_test

import (
	"net/http"
	"strings"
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

func TestSignupBadRequests(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr string
	}{
		{name: "extra field", input: `{"username":"mike", "password":"password", "extra":1}`, wantErr: "invalid request body"},
		{name: "malformed JSON", input: `{"username":"mike", "password":"password}`, wantErr: "invalid request body"},
		{name: "password 7 chars", input: `{"username":"mike", "password":"passwor"}`, wantErr: "password must be between 8 and 72 characters"},
		{name: "password 73 chars", input: `{"username":"mike", "password":"` + strings.Repeat("a", 73) + `"}`, wantErr: "password must be between 8 and 72 characters"},
		{name: "username empty", input: `{"username":"", "password":"password"}`, wantErr: "username must be between 1 and 20 characters with no leading or trailing spaces"},
		{name: "username 21 chars", input: `{"username":"` + strings.Repeat("a", 21) + `", "password":"password"}`, wantErr: "username must be between 1 and 20 characters with no leading or trailing spaces"},
		{name: "username leading space", input: `{"username":" mike", "password":"password"}`, wantErr: "username must be between 1 and 20 characters with no leading or trailing spaces"},
		{name: "username trailing space", input: `{"username":"mike ", "password":"password"}`, wantErr: "username must be between 1 and 20 characters with no leading or trailing spaces"},
		{name: "username zero-width space", input: `{"username": "mi\u200bke", "password": "password"}`, wantErr: "username contains invalid characters"},
		{name: "username null char", input: `{"username": "mi\u0000ke", "password": "password"}`, wantErr: "username contains invalid characters"},
		{name: "username newline char", input: `{"username": "mi\nke", "password": "password"}`, wantErr: "username contains invalid characters"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := strings.NewReader(tc.input)
			rec := doRequest(t, http.MethodPost, "/accounts", r)
			checkError(t, rec, http.StatusBadRequest, tc.wantErr)
		})
	}
}
