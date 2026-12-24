package testctrl

import (
	"encoding/json"
	assessmentsvc "gobackend/services/assessment"
	"gobackend/utils"
	"net/http"
)

func readTabReq(w http.ResponseWriter, r *http.Request) (userID, attemptID, tabID string, force bool, ok bool) {
	userID = r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return "", "", "", false, false
	}
	var req struct {
		AttemptID string `json:"attempt_id"`
		TabID     string `json:"tab_id"`
		Force     bool   `json:"force"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err.Error() != "EOF" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body", "code": "invalid_body"})
		return "", "", "", false, false
	}
	force = req.Force
	attemptID = req.AttemptID
	if attemptID == "" {
		attemptID = r.URL.Query().Get("attempt_id")
	}
	tabID = req.TabID
	if tabID == "" {
		tabID = r.URL.Query().Get("tab_id")
	}
	return userID, attemptID, tabID, force, true
}

// TabAcquireHandler claims the exam session for a tab; also used as heartbeat.
// Returns 409 when another live tab owns the attempt.
func TabAcquireHandler(slug string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, attemptID, tabID, force, ok := readTabReq(w, r)
		if !ok {
			return
		}
		if tabID == "" {
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "tab_id is required"})
			return
		}
		conflict, err := assessmentsvc.AcquireAttemptTab(slug, userID, attemptID, tabID, force)
		if err != nil {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "No active attempt found"})
			return
		}
		if conflict {
			utils.RespondJSON(w, http.StatusConflict, map[string]interface{}{"error": "Exam is open in another tab", "duplicate": true})
			return
		}
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
	}
}

// TabReleaseHandler frees the attempt when a tab closes.
func TabReleaseHandler(slug string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, attemptID, tabID, _, ok := readTabReq(w, r)
		if !ok {
			return
		}
		_ = assessmentsvc.ReleaseAttemptTab(slug, userID, attemptID, tabID)
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
	}
}
