package student

import (
	"encoding/json"
	"errors"
	"net/http"

	newssvc "gobackend/services/newsletter"
	"gobackend/utils"
)

// SubscribeNewsletter — POST /api/public/newsletter
func SubscribeNewsletter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email  string `json:"email"`
		Source string `json:"source"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	if err := newssvc.Subscribe(req.Email, req.Source, r.RemoteAddr); err != nil {
		if errors.Is(err, newssvc.ErrInvalidEmail) {
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not subscribe right now"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "You're subscribed. Look out for our next email."})
}
