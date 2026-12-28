package accounts

import (
	"log"
	"net/http"
)

const pageSize = 20

type leaderboardEntry struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Level    int32  `json:"level"`
	Xp       int64  `json:"xp"`
}
type leaderboardResponse struct {
	Entries []leaderboardEntry `json:"entries"`
}

func (s *Server) handleLeaderboard(w http.ResponseWriter, req *http.Request) {
	queryResp, err := s.q.LeaderboardTop(req.Context(), pageSize)
	if err != nil {
		log.Printf("error getting leaderboard: %v", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	var body leaderboardResponse
	body.Entries = make([]leaderboardEntry, 0, len(queryResp))

	for _, queryEntry := range queryResp {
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
