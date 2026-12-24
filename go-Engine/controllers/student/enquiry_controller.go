package student

import (
	"encoding/json"
	"errors"
	"net/http"

	"gobackend/models"
	studentsvc "gobackend/services/student"
	"gobackend/utils"
)

// CreateEnquiry — POST /api/enquiry
func CreateEnquiry(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	var req models.EnquiryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}

	email := r.Header.Get("X-User-Email")
	enquiry, err := studentsvc.CreateEnquiry(id, email, req)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrEnquiryName),
			errors.Is(err, studentsvc.ErrEnquiryEmail),
			errors.Is(err, studentsvc.ErrEnquiryMessage):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not send your message"})
		}
		return
	}

	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{
		"message": "Thanks — your message has been sent. Our team will get back to you shortly.",
		"enquiry": enquiry,
	})
}

// ListEnquiries — GET /api/enquiries
func ListEnquiries(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	query := studentsvc.ParseListQuery(r.URL.Query())
	rows, total, err := studentsvc.ListEnquiriesPaged(id, query)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load your enquiries"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"count":     len(rows),
		"total":     total,
		"page":      query.Page,
		"page_size": query.PageSize,
		"pages":     pagesOf(total, query.PageSize),
		"enquiries": rows,
	})
}

// CreatePublicEnquiry — POST /api/public/contact
// Public contact/career form endpoint. Unlike /api/enquiry it does not require
// an account: the visitor supplies their own name/email. Responses follow the
// same contract — validation failures are 400 with a helpful message; storage
// failures are 500 and never leak internals.
func CreatePublicEnquiry(w http.ResponseWriter, r *http.Request) {
	var req models.EnquiryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Invalid request body.")
		return
	}
	// userID empty for anonymous submissions; the service falls back to the
	// supplied email, which is what we want for a public contact form.
	enquiry, err := studentsvc.CreateEnquiry("", "", req)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrEnquiryName):
			utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "Please enter your name.")
		case errors.Is(err, studentsvc.ErrEnquiryEmail):
			utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "Please enter a valid email address.")
		case errors.Is(err, studentsvc.ErrEnquiryMessage):
			utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "Please enter a message.")
		default:
			utils.RespondError(w, http.StatusInternalServerError, utils.CodeInternalError,
				"We couldn't send your message right now. Please email info@tru.360degweb.com instead.")
		}
		return
	}

	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{
		"message": "Thanks — your message has been sent. Our team will get back to you shortly.",
		"id":      enquiry.ID,
	})
}
