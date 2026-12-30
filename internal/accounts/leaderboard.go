package accounts

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/mike-moseley/redoubt/internal/accounts/queries"
)

const pageSize = 20

type leaderboardEntry struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Level    int32  `json:"level"`
	Xp       int64  `json:"xp"`
}

type leaderboardResponse struct {
	Entries    []leaderboardEntry `json:"entries"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

type leaderboardCursor struct {
	Xp          int64     `json:"xp"`
	XpUpdatedAt time.Time `json:"xp_updated_at"`
	ID          uuid.UUID `json:"id"`
}

func (c leaderboardCursor) encode() (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func decodeCursor(s string) (leaderboardCursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return leaderboardCursor{}, err
	}

	var cursor leaderboardCursor
	err = json.Unmarshal(b, &cursor)
	if err != nil {
		return leaderboardCursor{}, err
	}

	if cursor.ID == uuid.Nil || cursor.XpUpdatedAt.IsZero() {
		return leaderboardCursor{}, errors.New("invalid cursor")
	}
	return cursor, nil
}

func (s *Server) handleLeaderboard(w http.ResponseWriter, req *http.Request) {
	cursorParam := req.URL.Query().Get("cursor")

	var rows []queries.Leaderboard
	var cursor leaderboardCursor
	var err error

	if cursorParam == "" {
		rows, err = s.q.LeaderboardTop(req.Context(), pageSize+1)
	} else {
		cursor, err = decodeCursor(cursorParam)
		if err != nil {
			log.Printf("error decoding cursor: %v", err)
			writeError(w, http.StatusBadRequest, "invalid cursor")
			return
		}
		rows, err = s.q.LeaderboardAfter(req.Context(), queries.LeaderboardAfterParams{
			Xp:          cursor.Xp,
			XpUpdatedAt: cursor.XpUpdatedAt,
			ID:          cursor.ID,
			PageSize:    pageSize + 1,
		})
	}
	if err != nil {
		log.Printf("error getting leaderboard: %v", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	var body leaderboardResponse
	if len(rows) > pageSize {
		rows = rows[:pageSize]
		cursorStart := rows[len(rows)-1]
		cursor = leaderboardCursor{
			Xp:          cursorStart.Xp,
			XpUpdatedAt: cursorStart.XpUpdatedAt,
			ID:          cursorStart.ID,
		}
		encodedCursor, err := cursor.encode()
		if err != nil {
			log.Printf("error encoding leaderboard cursor: %v", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		body.NextCursor = encodedCursor
	}

	body.Entries = make([]leaderboardEntry, 0, len(rows))

	for _, queryEntry := range rows {
		entry := leaderboardEntry{
			Username: queryEntry.Username,
			Name:     queryEntry.Name,
			Level:    queryEntry.Level,
			Xp:       queryEntry.Xp,
		}
		body.Entries = append(body.Entries, entry)
	}

	writeJSON(w, http.StatusOK, body)
}
