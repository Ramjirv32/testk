package admin

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"gobackend/middleware"

	authsvc "gobackend/services/auth"
	"gobackend/services/realtime"
	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

func GetAllUsers(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	users, total, err := authsvc.GetUsersPage(p.Query, r.URL.Query().Get("role"), r.URL.Query().Get("verified"), p.Page, p.Limit)
	if err != nil {
		log.Printf(" Error fetching users: %v", err)
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Failed to fetch users",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"count": len(users),
		"users": users,
	}, total, p))
}

func DeleteUser(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	email := vars["email"]

	if email == "" {
		utils.RespondError(w, http.StatusBadRequest, "Email required", "missing_email")
		return
	}

	// Server-side self-guard: an admin must not delete their own account
	// through this endpoint — losing the last active admin locks the panel.
	if caller, _ := r.Context().Value(middleware.UserEmailKey).(string); caller != "" && strings.EqualFold(caller, email) {
		utils.RespondError(w, http.StatusForbidden, "You cannot delete your own account.", "self_delete_forbidden")
		return
	}

	// Students are archived (soft delete) so their results, payments and
	// surveys stay intact. Admin/gre accounts are still hard-deleted.
	if target, lookupErr := authsvc.AdminGetUser(email); lookupErr == nil && target.Role == "user" {
		if err := studentsvc.AdminSoftDeleteStudent(target.ID); err != nil {
			utils.RespondInternalError(w, "DeleteUser", err)
			return
		}
		realtime.BroadcastUserDeleted(email)
		utils.RespondJSON(w, http.StatusOK, map[string]string{
			"message": "Student archived. Their records are kept and can be restored from Students → Archived.",
			"email":   email,
		})
		return
	}

	err := authsvc.DeleteUser(email)
	if err != nil {
		if errors.Is(err, authsvc.ErrUserNotFound) {
			utils.RespondError(w, http.StatusNotFound, "No user found with this email.", "user_not_found")
			return
		}
		utils.RespondInternalError(w, "DeleteUser", err)
		return
	}

	realtime.BroadcastUserDeleted(email)

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "User deleted successfully",
		"email":   email,
	})
}

// UpdateUser — PUT /api/admin/users/{email}
func UpdateUser(w http.ResponseWriter, r *http.Request) {
	var req authsvc.AdminUserUpdate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	u, err := authsvc.AdminUpdateUser(mux.Vars(r)["email"], req)
	if err != nil {
		switch {
		case errors.Is(err, authsvc.ErrManagedUserNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, authsvc.ErrManagedEmailTaken):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "Another account already uses that email."})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to update the user"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "User updated.", "user": u})
}

// SetUserVerified — PATCH /api/admin/users/{email}/verify
func SetUserVerified(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Verified bool `json:"verified"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	if err := authsvc.AdminSetUserVerified(mux.Vars(r)["email"], req.Verified); err != nil {
		if errors.Is(err, authsvc.ErrManagedUserNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to update the user"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Verification updated."})
}

// SetUserDisabled — PATCH /api/admin/users/{email}/status
func SetUserDisabled(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Disabled bool `json:"disabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	// Self-guard: disabling your own account revokes the session you are using
	// and can leave the panel without an active admin.
	if caller, _ := r.Context().Value(middleware.UserEmailKey).(string); req.Disabled && caller != "" &&
		strings.EqualFold(caller, mux.Vars(r)["email"]) {
		utils.RespondError(w, http.StatusForbidden, "You cannot disable your own account.", "self_disable_forbidden")
		return
	}
	if err := authsvc.AdminSetUserDisabled(mux.Vars(r)["email"], req.Disabled); err != nil {
		if errors.Is(err, authsvc.ErrManagedUserNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to update the user"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "User status updated."})
}

// ResetUserPassword — POST /api/admin/users/{email}/reset-password
func ResetUserPassword(w http.ResponseWriter, r *http.Request) {
	temp, emailSent, err := authsvc.AdminResetUserPassword(mux.Vars(r)["email"])
	if err != nil {
		if errors.Is(err, authsvc.ErrManagedUserNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to reset the password"})
		return
	}
	message := "Temporary password generated and emailed to the user."
	if !emailSent {
		message = "Temporary password generated, but the email could not be sent. Share it with the user manually."
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message":            message,
		"temporary_password": temp,
		"email_sent":         emailSent,
	})
}

// GetUser — GET /api/admin/users/{email}
func GetUser(w http.ResponseWriter, r *http.Request) {
	u, err := authsvc.AdminGetUser(mux.Vars(r)["email"])
	if err != nil {
		if errors.Is(err, authsvc.ErrManagedUserNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch the user"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"user": u})
}
