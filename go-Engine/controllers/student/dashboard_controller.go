package student

import (
	"errors"
	"net/http"

	studentsvc "gobackend/services/student"
	"gobackend/utils"
)

// GetSummary — GET /api/dashboard/summary
func GetSummary(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	summary, err := studentsvc.GetDashboardSummary(id)
	if err != nil {
		if errors.Is(err, studentsvc.ErrNoUser) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "User not found"})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not build the dashboard summary"})
		return
	}

	utils.RespondJSON(w, http.StatusOK, summary)
}

// GetCurrentSubscription — GET /api/subscription/current
func GetCurrentSubscription(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	used, _ := studentsvc.CountSurveys(id)
	sub, err := studentsvc.CurrentSubscription(id, used)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the subscription"})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"subscription": sub})
}
