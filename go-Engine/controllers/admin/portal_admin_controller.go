package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"gobackend/middleware"
	"gobackend/models"
	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// ---------------------------------------------------------------------------
// Subscription plans — port of SubscriptionDetailController
// ---------------------------------------------------------------------------

func AdminListSubscriptions(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	plans, total, err := studentsvc.AdminListPlans(p.Query, p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch subscription plans"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{"count": len(plans), "plans": plans}, total, p))
}

func AdminCreateSubscription(w http.ResponseWriter, r *http.Request) {
	var req models.PlanUpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}

	plan, err := studentsvc.CreatePlan(req)
	if err != nil {
		respondPlanError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{
		"message": "Subscription plan created successfully.",
		"plan":    plan,
	})
}

func AdminUpdateSubscription(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	var req models.PlanUpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}

	plan, err := studentsvc.UpdatePlan(id, req)
	if err != nil {
		respondPlanError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Subscription plan updated successfully.",
		"plan":    plan,
	})
}

func AdminSetSubscriptionStatus(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	if err := studentsvc.SetPlanStatus(id, req.Status); err != nil {
		respondPlanError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Plan status updated."})
}

func AdminDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	if err := studentsvc.DeletePlan(id); err != nil {
		respondPlanError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Subscription plan deleted successfully."})
}

func respondPlanError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, studentsvc.ErrPlanNotFound):
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, studentsvc.ErrPlanExists), errors.Is(err, studentsvc.ErrPlanInUse):
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, studentsvc.ErrPlanName),
		errors.Is(err, studentsvc.ErrPlanAmount),
		errors.Is(err, studentsvc.ErrPlanDuration),
		errors.Is(err, studentsvc.ErrPlanStatus):
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not complete the request"})
	}
}

// ---------------------------------------------------------------------------
// Enquiries — port of EnquireDetailsController
// ---------------------------------------------------------------------------

func AdminListEnquiries(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimSpace(r.URL.Query().Get("type"))
	if kind != "university" {
		kind = "contact"
	}

	p := utils.ParsePageParams(r, 20, 100)
	rows, total, err := studentsvc.AdminListEnquiries(kind, p.Query, r.URL.Query().Get("status"), p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch enquiries"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"count":     len(rows),
		"enquiries": rows,
	}, total, p))
}

func AdminDeleteEnquiry(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	if err := studentsvc.DeleteEnquiry(id); err != nil {
		if errors.Is(err, studentsvc.ErrEnquiryNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to delete the enquiry"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Enquiry deleted successfully."})
}

// ---------------------------------------------------------------------------
// Attendance master + college mapping — port of AttendanceController
// ---------------------------------------------------------------------------

func AdminListAttendances(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	rows, total, err := studentsvc.ListAttendances(p.Query, p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch attendance options"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"count":       len(rows),
		"attendances": rows,
	}, total, p))
}

func AdminCreateAttendance(w http.ResponseWriter, r *http.Request) {
	var req models.AttendanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.CreateAttendance(req)
	if err != nil {
		respondAttendanceError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{
		"message":    "Attendance option added successfully.",
		"attendance": row,
	})
}

func AdminUpdateAttendance(w http.ResponseWriter, r *http.Request) {
	var req models.AttendanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.UpdateAttendance(mux.Vars(r)["id"], req)
	if err != nil {
		respondAttendanceError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Attendance option updated.", "attendance": row})
}

func AdminDeleteAttendance(w http.ResponseWriter, r *http.Request) {
	if err := studentsvc.DeleteAttendance(mux.Vars(r)["id"]); err != nil {
		respondAttendanceError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Attendance option deleted."})
}

func AdminSearchColleges(w http.ResponseWriter, r *http.Request) {
	rows, err := studentsvc.SearchColleges(r.URL.Query().Get("q"))
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to search colleges"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"colleges": rows})
}

func AdminGetCollegeAttendance(w http.ResponseWriter, r *http.Request) {
	row, err := studentsvc.GetCollegeAttendance(r.URL.Query().Get("college"))
	if err != nil {
		respondAttendanceError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"mapping": row})
}

func AdminSetCollegeAttendance(w http.ResponseWriter, r *http.Request) {
	var req models.CollegeAttendanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.SetCollegeAttendance(req)
	if err != nil {
		respondAttendanceError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Attendance mapping saved.",
		"mapping": row,
	})
}

func respondAttendanceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, studentsvc.ErrAttendanceNotFound),
		errors.Is(err, studentsvc.ErrCollegeNotFound):
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, studentsvc.ErrAttendanceName):
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, studentsvc.ErrAttendanceExists):
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not complete the request"})
	}
}

// AdminUpdateEnquiryStatus — PATCH /api/admin/enquiries/{id}/status
func AdminUpdateEnquiryStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	if err := studentsvc.UpdateEnquiryStatus(mux.Vars(r)["id"], req.Status); err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrEnquiryStatus):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrEnquiryNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not update the enquiry"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Enquiry status updated."})
}

// ---------------------------------------------------------------------------
// Subscriber operations
// ---------------------------------------------------------------------------

// AdminCancelSubscription — POST /api/admin/subscribers/{id}/cancel
func AdminCancelSubscription(w http.ResponseWriter, r *http.Request) {
	if err := studentsvc.AdminCancelSubscription(mux.Vars(r)["id"]); err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrSubscriptionNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrSubscriptionNotActive):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not cancel the subscription"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Subscription will end on its current end date."})
}

// AdminExtendSubscription — POST /api/admin/subscribers/{id}/extend
func AdminExtendSubscription(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Days int `json:"days"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	sub, err := studentsvc.AdminExtendSubscription(mux.Vars(r)["id"], req.Days)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrSubscriptionNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrExtensionDays):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not extend the subscription"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Subscription extended.", "subscription": sub})
}

// AdminChangeSubscriptionPlan — POST /api/admin/subscribers/{id}/plan
func AdminChangeSubscriptionPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PlanID        string `json:"plan_id"`
		PaymentMethod string `json:"payment_method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	sub, err := studentsvc.AdminChangeSubscriptionPlan(mux.Vars(r)["id"], req.PlanID, req.PaymentMethod)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrSubscriptionNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrPlanNotFound):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Please choose a valid plan."})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not change the plan"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Plan changed.", "subscription": sub})
}

// ---------------------------------------------------------------------------
// Payment operations
// ---------------------------------------------------------------------------

// AdminGetPayment — GET /api/admin/payments/{id}
func AdminGetPayment(w http.ResponseWriter, r *http.Request) {
	order, err := studentsvc.AdminGetPayment(mux.Vars(r)["id"])
	if err != nil {
		if errors.Is(err, studentsvc.ErrOrderNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the payment"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, order)
}

// AdminRefundPayment — POST /api/admin/payments/{id}/refund
func AdminRefundPayment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount float64 `json:"amount"`
		Reason string  `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	by, _ := r.Context().Value(middleware.UserEmailKey).(string)
	order, err := studentsvc.AdminRefundPayment(mux.Vars(r)["id"], req.Amount, req.Reason, by)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrOrderNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrOrderNotRefundable):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "Only paid payments can be refunded."})
		case errors.Is(err, studentsvc.ErrInvalidRefund):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not refund the payment"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Payment marked refunded.", "payment": order})
}

// AdminSetPaymentStatus — PATCH /api/admin/payments/{id}/status
func AdminSetPaymentStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	if err := studentsvc.AdminSetPaymentStatus(mux.Vars(r)["id"], req.Status); err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrOrderStatus):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Choose a valid status."})
		case errors.Is(err, studentsvc.ErrOrderNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrOrderNotPending):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "This order is no longer pending; refresh and check its current status."})
		case errors.Is(err, studentsvc.ErrPlanNotFound), errors.Is(err, studentsvc.ErrPlanInactive):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "The plan on this order is no longer available; cancel the order instead."})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not update the payment"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Payment status updated."})
}

// ---------------------------------------------------------------------------
// Enquiry reply
// ---------------------------------------------------------------------------

// AdminReplyEnquiry — POST /api/admin/enquiries/{id}/reply
func AdminReplyEnquiry(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reply string `json:"reply"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	by, _ := r.Context().Value(middleware.UserEmailKey).(string)
	if err := studentsvc.AdminReplyEnquiry(mux.Vars(r)["id"], req.Reply, by); err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrEnquiryNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Reply saved."})
}

// AdminListCollegeMappings — GET /api/admin/college-mappings?q=&page=&limit=
func AdminListCollegeMappings(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	rows, total, err := studentsvc.AdminListCollegeMappings(p.Query, p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch college mappings"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"count":    len(rows),
		"mappings": rows,
	}, total, p))
}
