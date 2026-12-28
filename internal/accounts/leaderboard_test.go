package accounts_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mike-moseley/redoubt/internal/testdb"
)

func TestLeaderboardOK(t *testing.T) {
	reset(t)
	resp := doJSON(t, http.MethodGet, "/leaderboard", nil)
	if resp.Code != http.StatusOK {
		t.Fatalf("Error getting leaderboard: %v", resp.Code)
	}
	if !strings.Contains(resp.Body.String(), `"entries":[]`) {
		t.Fatalf("Incorrect json in response body: %s", resp.Body.String())
	}
}

func TestLeaderboardRankings(t *testing.T) {
	reset(t)
	alex := testdb.CreateAccount(t, pool, "alex")
	testdb.CreateCharacterWithXP(t, pool, alex, "alexchar", 1438)

	brian := testdb.CreateAccount(t, pool, "brian")
	testdb.CreateCharacterWithXP(t, pool, brian, "brian-2", 1)
	testdb.CreateCharacterWithXP(t, pool, brian, "brian-1", 127000)

	resp := doJSON(t, http.MethodGet, "/leaderboard", nil)
	if resp.Code != http.StatusOK {
		t.Fatalf("Error getting leaderboard: %v", resp.Code)
	}

	var leaderboardResp testLeaderboardResp
	err := json.Unmarshal(resp.Body.Bytes(), &leaderboardResp)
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
