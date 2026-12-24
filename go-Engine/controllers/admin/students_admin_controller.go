package admin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"gobackend/middleware"
	"gobackend/services/audit"
	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// Per-admin cap for ad-hoc student emails. An admin should not be able to send
// unlimited mail from the platform; 20/hour is generous for real support work.
var (
	emailBudgetMu sync.Mutex
	emailBudget   = map[string]struct {
		count   int
		resetAt time.Time
	}{}
)

func takeEmailBudget(actor string) bool {
	emailBudgetMu.Lock()
	defer emailBudgetMu.Unlock()
	now := time.Now()
	entry := emailBudget[actor]
	if entry.resetAt.Before(now) {
		emailBudget[actor] = struct {
			count   int
			resetAt time.Time
		}{count: 1, resetAt: now.Add(time.Hour)}
		return true
	}
	if entry.count >= 20 {
		return false
	}
	entry.count++
	emailBudget[actor] = entry
	return true
}

// AdminListStudents — GET /api/admin/students?search=&status=&plan=
func AdminListStudents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := utils.ParsePageParams(r, 20, 100)
	rows, total, err := studentsvc.AdminListStudents(q.Get("search"), q.Get("status"), q.Get("plan"), q.Get("verified"), p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch students"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"count":    len(rows),
		"students": rows,
	}, total, p))
}

// AdminGetStudent — GET /api/admin/students/{id}
func AdminGetStudent(w http.ResponseWriter, r *http.Request) {
	detail, err := studentsvc.AdminStudentDetailByID(mux.Vars(r)["id"])
	if err != nil {
		if errors.Is(err, studentsvc.ErrStudentNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch the student"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, detail)
}

// AdminPatchStudentStatus — PATCH /api/admin/students/{id}/status
func AdminPatchStudentStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Disabled bool `json:"disabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	if err := studentsvc.AdminSetStudentDisabled(mux.Vars(r)["id"], req.Disabled); err != nil {
		if errors.Is(err, studentsvc.ErrStudentNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to update the student"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Student status updated."})
}

// AdminAssignStudentPlan — POST /api/admin/students/{id}/subscription
func AdminAssignStudentPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PlanID        string `json:"plan_id"`
		PaymentMethod string `json:"payment_method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	sub, err := studentsvc.AdminAssignPlan(mux.Vars(r)["id"], req.PlanID, req.PaymentMethod)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrStudentNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrStudentPlan):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to update the student's plan"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Student plan updated.", "subscription": sub})
}

// AdminResetStudentPassword — POST /api/admin/students/{id}/reset-password
func AdminResetStudentPassword(w http.ResponseWriter, r *http.Request) {
	temp, err := studentsvc.AdminResetStudentPassword(mux.Vars(r)["id"])
	if err != nil {
		if errors.Is(err, studentsvc.ErrStudentNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to reset the password"})
		return
	}
	payload := map[string]interface{}{
		"message": "Temporary password generated. The student must change it at next sign-in.",
	}
	// Never echo a live credential in a production response; local/dev keeps
	// it so the flow can be tested without SMTP.
	if !strings.EqualFold(os.Getenv("ENVIRONMENT"), "production") {
		payload["temporary_password"] = temp
	}
	utils.RespondJSON(w, http.StatusOK, payload)
}

// AdminListPayments — GET /api/admin/payments
func AdminListPayments(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	rows, total, err := studentsvc.AdminListPayments(p.Query, strings.TrimSpace(r.URL.Query().Get("status")), r.URL.Query().Get("from"), r.URL.Query().Get("to"), p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch payments"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"count":      len(rows),
		"payments":   rows,
		"paid_total": studentsvc.AdminPaymentsPaidTotal(p.Query, strings.TrimSpace(r.URL.Query().Get("status")), r.URL.Query().Get("from"), r.URL.Query().Get("to")),
	}, total, p))
}

// AdminListSubscribers — GET /api/admin/subscribers
func AdminListSubscribers(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	rows, total, err := studentsvc.AdminListSubscribers(strings.TrimSpace(r.URL.Query().Get("status")), p.Query, p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch subscribers"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"count":       len(rows),
		"subscribers": rows,
	}, total, p))
}

// AdminCancelPayment — POST /api/admin/payments/{id}/cancel
func AdminCancelPayment(w http.ResponseWriter, r *http.Request) {
	if err := studentsvc.CancelOrder("", mux.Vars(r)["id"], true); err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrOrderNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrOrderNotPending):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not cancel the payment"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Payment cancelled."})
}

// AdminUpdateStudent — PUT /api/admin/students/{id}
func AdminUpdateStudent(w http.ResponseWriter, r *http.Request) {
	var req studentsvc.AdminStudentUpdate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	detail, err := studentsvc.AdminUpdateStudent(mux.Vars(r)["id"], req)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrStudentNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrStudentEmailTaken):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "Another account already uses that email."})
		case errors.Is(err, studentsvc.ErrStudentEmailInvalid):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to update the student"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Student profile updated.", "detail": detail})
}

// AdminSetStudentVerified — PATCH /api/admin/students/{id}/verify
func AdminSetStudentVerified(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Verified bool `json:"verified"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	if err := studentsvc.AdminSetStudentVerified(mux.Vars(r)["id"], req.Verified); err != nil {
		if errors.Is(err, studentsvc.ErrStudentNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to update the student"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Verification updated."})
}

// AdminDeleteStudent — DELETE /api/admin/students/{id}
func AdminDeleteStudent(w http.ResponseWriter, r *http.Request) {
	if err := studentsvc.AdminSoftDeleteStudent(mux.Vars(r)["id"]); err != nil {
		if errors.Is(err, studentsvc.ErrStudentNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to delete the student"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Student archived. Their records are kept and can be restored."})
}

// AdminRestoreStudent — POST /api/admin/students/{id}/restore
func AdminRestoreStudent(w http.ResponseWriter, r *http.Request) {
	if err := studentsvc.AdminRestoreStudent(mux.Vars(r)["id"]); err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrStudentNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrStudentNotArchived):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to restore the student"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Student restored."})
}

// AdminListStudentTests — GET /api/admin/students/{id}/tests?page=&limit=
func AdminListStudentTests(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	rows, total, err := studentsvc.AdminStudentTests(mux.Vars(r)["id"], p.Page, p.Limit)
	if err != nil {
		if errors.Is(err, studentsvc.ErrStudentNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch the test history"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"count": len(rows),
		"tests": rows,
	}, total, p))
}

// AdminListStudentNotes — GET /api/admin/students/{id}/notes
func AdminListStudentNotes(w http.ResponseWriter, r *http.Request) {
	rows, err := studentsvc.ListStudentNotes(mux.Vars(r)["id"])
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load notes"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(rows), "notes": rows})
}

// AdminAddStudentNote — POST /api/admin/students/{id}/notes
func AdminAddStudentNote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	note, err := studentsvc.AddStudentNote(mux.Vars(r)["id"], req.Note, r.Header.Get("X-User-Email"))
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{"message": "Note added.", "note": note})
}

// AdminDeleteStudentNote — DELETE /api/admin/students/{id}/notes/{noteID}
func AdminDeleteStudentNote(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	if err := studentsvc.DeleteStudentNote(vars["id"], vars["noteID"]); err != nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Note deleted."})
}

// AdminEmailStudent — POST /api/admin/students/{id}/email
func AdminEmailStudent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject string `json:"subject"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	actor, _ := r.Context().Value(middleware.UserEmailKey).(string)
	actorID, _ := r.Context().Value(middleware.UserIDKey).(string)
	if strings.TrimSpace(actor) == "" {
		actor = actorID
	}
	if !takeEmailBudget(actor) {
		utils.RespondJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": "Too many student emails sent. Please wait before sending another.",
		})
		return
	}
	if err := studentsvc.EmailStudent(mux.Vars(r)["id"], req.Subject, req.Message); err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrStudentEmailContent):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrStudentNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		}
		return
	}
	sum := sha256.Sum256([]byte(req.Message))
	audit.Log(actorID, actor, "student.email", "student", mux.Vars(r)["id"], r.RemoteAddr, map[string]interface{}{
		"subject":        strings.TrimSpace(req.Subject),
		"message_chars":  len(req.Message),
		"message_sha256": hex.EncodeToString(sum[:]),
	})
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Email sent to the student."})
}

// AdminResendStudentVerification — POST /api/admin/students/{id}/resend-verification
func AdminResendStudentVerification(w http.ResponseWriter, r *http.Request) {
	if err := studentsvc.ResendVerification(mux.Vars(r)["id"]); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, studentsvc.ErrStudentNotFound) {
			status = http.StatusNotFound
		}
		utils.RespondJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Verification email sent."})
}
