package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	certificatesvc "gobackend/services/certificate"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// AdminDownloadCertificate — GET /api/admin/certificates/{slug}/{resultID}
func AdminDownloadCertificate(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	cert, err := certificatesvc.GetPDFForAdmin(vars["slug"], vars["resultID"])
	if err != nil {
		if errors.Is(err, certificatesvc.ErrNotCompleted) || errors.Is(err, certificatesvc.ErrNotEligible) {
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Certificate not available"})
		return
	}
	name := strings.ReplaceAll(cert.CertNo, "/", "-")
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="TRU-Certificate-%s.pdf"`, name))
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(cert.PDF)
}

// AdminRevokeCertificate — POST /api/admin/certificates/{no}/revoke
func AdminRevokeCertificate(w http.ResponseWriter, r *http.Request) {
	no := mux.Vars(r)["no"]
	var req struct {
		Revoked bool `json:"revoked"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	if err := certificatesvc.Revoke(no, req.Revoked); err != nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Certificate status updated."})
}
