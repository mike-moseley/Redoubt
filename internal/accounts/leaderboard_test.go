package accounts_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mike-moseley/redoubt/internal/testdb"
)

func TestLeaderboardOK(t *testing.T) {
	reset(t)
	rec := doJSON(t, http.MethodGet, "/leaderboard", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("Error getting leaderboard: %v", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"entries":[]`) {
		t.Fatalf("Incorrect json in response body: %s", rec.Body.String())
	}
}

func TestLeaderboardRankings(t *testing.T) {
	reset(t)
	alex := testdb.CreateAccount(t, pool, "alex")
	testdb.CreateCharacterWithXP(t, pool, alex, "alexchar", 1438)

	brian := testdb.CreateAccount(t, pool, "brian")
	testdb.CreateCharacterWithXP(t, pool, brian, "brian-2", 1)
	testdb.CreateCharacterWithXP(t, pool, brian, "brian-1", 127000)

	rec := doJSON(t, http.MethodGet, "/leaderboard", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("Error getting leaderboard: %v", rec.Code)
	}

	var leaderboardResp testLeaderboardResp
	err := json.Unmarshal(rec.Body.Bytes(), &leaderboardResp)
	if err != nil {
		t.Fatalf("Error unmarshaling JSON response: %v", err)
	}
	wants := []testLeaderboardEntry{
		{
			Username: "brian",
			Name:     "brian-1",
			Level:    50,
			Xp:       127000,
		},
		{
			Username: "alex",
			Name:     "alexchar",
			Level:    9,
			Xp:       1438,
		},
		{
			Username: "brian",
			Name:     "brian-2",
			Level:    1,
			Xp:       1,
		},
	}

	if len(leaderboardResp.Entries) != len(wants) {
		t.Fatalf("Leaderboard length mismatch: have %d, want %d", len(leaderboardResp.Entries), len(wants))
	}

	for i, entry := range leaderboardResp.Entries {
		if entry != wants[i] {
			t.Errorf("Leaderboard entry mismatch on index %d: have %+v, want %+v", i, entry, wants[i])
		}
	}
}

func TestLeaderboardExactCursor(t *testing.T) {
	reset(t)
	accounts := testdb.PopulateAccounts(t, pool, 20)
	testdb.PopulateCharactersWithXP(t, pool, accounts, 1000, 20, "")

	rec := doJSON(t, http.MethodGet, "/leaderboard", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("Error getting leaderboard: %v", rec.Code)
	}

	var leaderboardResp testLeaderboardResp
	err := json.Unmarshal(rec.Body.Bytes(), &leaderboardResp)
	if err != nil {
		t.Fatalf("Error unmarshaling JSON response: %v", err)
	}
	if len(leaderboardResp.Entries) != 20 {
		t.Errorf("Leaderboard entries count mismatch: have %d, want %d", len(leaderboardResp.Entries), 20)
	}
	if strings.Contains(rec.Body.String(), "next_cursor") {
		t.Errorf("Response body should not contain `next_cursor` field")
	}
}

func TestLeaderboardBadCursor(t *testing.T) {
	tests := []struct {
		name   string
		cursor string
	}{
		{name: "empty JSON object", cursor: base64.RawURLEncoding.EncodeToString([]byte("{}"))},
		{name: "bad base64", cursor: "notB@se64"},
		{name: "good base64, bad JSON", cursor: base64.RawURLEncoding.EncodeToString([]byte("base64NotJSON"))},
		{name: "incomplete entry", cursor: base64.RawURLEncoding.EncodeToString([]byte(`{"xp":5}`))},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := fmt.Sprintf("/leaderboard?cursor=%s", url.QueryEscape(tc.cursor))
			rec := doJSON(t, http.MethodGet, path, nil)
			checkError(t, rec, http.StatusBadRequest, "invalid cursor")
		})
	}
}

func TestLeaderboardCursorWalk(t *testing.T) {
	reset(t)
	ctx := t.Context()
	accounts := testdb.PopulateAccounts(t, pool, 15)
	chars := testdb.PopulateCharactersWithXP(t, pool, accounts, 1000, 15, "0")

	medXPChars := testdb.PopulateCharactersWithXP(t, pool, accounts, 2000, 15, "1")
	baseTime := time.Date(2020, time.April, 1, 1, 0, 0, 123456000, time.UTC)
	for _, char := range medXPChars {
		_, err := pool.Exec(ctx, "UPDATE characters SET xp_updated_at = $1 WHERE id = $2", baseTime, char.ID)
		if err != nil {
			t.Fatalf("Error updating row in characters table: %v", err)
		}
	}
	chars = append(chars, medXPChars...)
	chars = append(chars, testdb.PopulateCharactersWithXP(t, pool, accounts, 3000, 15, "2")...)

	seen := make(map[string]bool)
	prevXP := math.MaxInt
	cursor := ""
	pages := 0
	path := "/leaderboard"
	for {
		if cursor != "" {
			path = fmt.Sprintf("/leaderboard?cursor=%s", url.QueryEscape(cursor))
		}

		rec := doJSON(t, http.MethodGet, path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("Error getting leaderboard: %v", rec.Code)
		}
		pages++
		if pages > 3 {
			t.Fatalf("Pages count mismatch: have %d, want 3", pages)
		}

		var leaderboardResp testLeaderboardResp
		err := json.Unmarshal(rec.Body.Bytes(), &leaderboardResp)
		if err != nil {
			t.Fatalf("Error unmarshaling JSON response: %v", err)
		}

		entries := leaderboardResp.Entries
		for _, entry := range entries {
			if seen[entry.Name] {
				t.Fatalf("Leaderboard error: character appears multiple times\n  Name:%s, Page:%d", entry.Name, pages)
			}
			if entry.Xp > prevXP {
				t.Fatalf("Leaderboard error: XP increased as ranking decreased\n  Xp:%d, PrevXP:%d", entry.Xp, prevXP)
			}

			seen[entry.Name] = true
			prevXP = entry.Xp
		}

		cursor = leaderboardResp.NextCursor

		if leaderboardResp.NextCursor == "" {
			break
		}
	}
	if len(seen) != len(chars) {
		t.Fatalf("Leaderboard error: Not all characters appeared\n  Have: %d, want %d", len(seen), len(chars))
	}
	if pages != 3 {
		t.Fatalf("Pages count mismatch: have %d, want 3", pages)
	}
}
