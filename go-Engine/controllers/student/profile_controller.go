package student

import (
	"encoding/json"
	"errors"
	"net/http"

	"gobackend/models"
	studentsvc "gobackend/services/student"
	"gobackend/utils"
)

func userID(r *http.Request) string { return r.Header.Get("X-User-ID") }

// GetProfile — GET /api/profile
func GetProfile(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	profile, err := studentsvc.GetProfile(id)
	if err != nil {
		if errors.Is(err, studentsvc.ErrNoUser) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "User not found"})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load profile"})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"profile": profile})
}

// UpdateProfile — PUT /api/profile
func UpdateProfile(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	var req models.StudentProfileUpdate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}

	profile, err := studentsvc.UpdateProfile(id, req)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrNoUser):
			utils.RespondError(w, http.StatusNotFound, utils.CodeNotFound, "We couldn't find your account. Please log in again.")
		case errors.Is(err, studentsvc.ErrNameRequired):
			utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "Please enter your name.")
		case errors.Is(err, studentsvc.ErrEmailRequired):
			utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "Please enter a valid email address.")
		default:
			// DB write failures are server errors — never 400 and never raw err text.
			utils.RespondError(w, http.StatusInternalServerError, utils.CodeInternalError,
				"We couldn't save your profile right now. Please try again in a few minutes.")
		}
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Profile updated successfully",
		"profile": profile,
	})
}
