package student

import (
	"encoding/json"
	"errors"
	"net/http"

	"gobackend/models"
	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// GetSubscriptionPlans — GET /api/subscription/plans
func GetSubscriptionPlans(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	plans, err := studentsvc.ListPlansForStudent(id)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load plans"})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"plans": plans})
}

// ChangeSubscription — POST /api/subscription/change
func ChangeSubscription(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	var req models.PlanChangeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}

	sub, err := studentsvc.ChangePlan(id, req)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrPlanNotFound):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "That plan is not available"})
		case errors.Is(err, studentsvc.ErrPlanInactive):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "That plan is not available for new subscriptions"})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not update your plan"})
		}
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message":      "Your plan has been updated.",
		"subscription": sub,
	})
}

// GetSubscriptionHistory — GET /api/subscription/history
func GetSubscriptionHistory(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	rows, err := studentsvc.SubscriptionHistory(id)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load billing history"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"subscriptions": rows})
}

// CheckoutSubscription — POST /api/subscription/checkout
func CheckoutSubscription(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	var req struct {
		PlanID string `json:"plan_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	summary, err := studentsvc.CheckoutPlan(id, r.Header.Get("X-User-Email"), "", req.PlanID)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrPlanNotFound):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "That plan is not available"})
		case errors.Is(err, studentsvc.ErrPlanInactive):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "That plan is not available for new subscriptions"})
		case errors.Is(err, studentsvc.ErrAlreadyOnPlan):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "already_on_plan"})
		case errors.Is(err, studentsvc.ErrPendingOrderExists):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "pending_order_exists"})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not start checkout"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, summary)
}

// ConfirmSubscription — POST /api/subscription/confirm
func ConfirmSubscription(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	var req struct {
		OrderID string `json:"order_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	sub, err := studentsvc.ConfirmOrder(id, req.OrderID)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrOrderNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "That order was not found"})
		case errors.Is(err, studentsvc.ErrOrderNotPending):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": "That order was already processed"})
		case errors.Is(err, studentsvc.ErrOrderStale):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "order_stale"})
		case errors.Is(err, studentsvc.ErrPlanNotFound), errors.Is(err, studentsvc.ErrPlanInactive):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "That plan is no longer available"})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not confirm the payment"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message":      "Payment confirmed. Your plan is updated.",
		"subscription": sub,
	})
}

// GetSubscriptionOrders — GET /api/subscription/orders
func GetSubscriptionOrders(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	rows, err := studentsvc.ListOrders(id)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load orders"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"orders": rows})
}

// GetSubscriptionOrder — GET /api/subscription/orders/{id}
func GetSubscriptionOrder(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	order, err := studentsvc.GetOrder(id, mux.Vars(r)["id"])
	if err != nil {
		if errors.Is(err, studentsvc.ErrOrderNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the order"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"order": order})
}

// CancelSubscriptionOrder — POST /api/subscription/orders/{id}/cancel
func CancelSubscriptionOrder(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	if err := studentsvc.CancelOrder(id, mux.Vars(r)["id"], false); err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrOrderNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrOrderNotPending):
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not cancel the order"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Order cancelled."})
}
