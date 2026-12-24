package student

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	certificatesvc "gobackend/services/certificate"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// DownloadCertificate — GET /api/certificates/{slug}/{resultID}
func DownloadCertificate(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	vars := mux.Vars(r)
	cert, err := certificatesvc.GetPDF(id, vars["slug"], vars["resultID"])
	if err != nil {
		respondCertificateError(w, err)
		return
	}
	name := strings.ReplaceAll(cert.CertNo, "/", "-")
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="TRU-Certificate-%s.pdf"`, name))
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(cert.PDF)
}

// ListCertificates — GET /api/certificates
func ListCertificates(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	rows, err := certificatesvc.ListForUser(id)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load your certificates"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(rows), "certificates": rows})
}

// VerifyCertificate — GET /api/public/certificates/{no}
func VerifyCertificate(w http.ResponseWriter, r *http.Request) {
	no := mux.Vars(r)["no"]
	cert, err := certificatesvc.VerifyByNo(no)
	if err != nil {
		if errors.Is(err, certificatesvc.ErrCertNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]interface{}{"valid": false, "error": "No certificate matches that number."})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]interface{}{"valid": false, "error": "Could not verify the certificate."})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"valid":   !cert.Revoked,
		"revoked": cert.Revoked,
		"cert_no": cert.CertNo,
		// Certificate numbers are sequential. Returning the full name made the
		// public endpoint an enumerable directory of students; mask it while
		// keeping the verification answer (valid / test / issued date).
		"name":        maskName(cert.UserName),
		"name_masked": true,
		"test":        cert.TestName,
		"outcome":     cert.Outcome,
		"issued_at":   cert.IssuedAt,
	})
}

// maskName keeps the first and last character of each word so a verifier can
// recognise the holder without exposing the full name to enumeration.
func maskName(name string) string {
	words := strings.Fields(name)
	if len(words) == 0 {
		return ""
	}
	out := make([]string, 0, len(words))
	for _, w := range words {
		r := []rune(w)
		switch {
		case len(r) <= 1:
			out = append(out, string(r)+"*")
		case len(r) == 2:
			out = append(out, string(r[:1])+"*")
		default:
			out = append(out, string(r[:1])+strings.Repeat("*", len(r)-2)+string(r[len(r)-1]))
		}
	}
	return strings.Join(out, " ")
}

func respondCertificateError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, certificatesvc.ErrUnknownTest), errors.Is(err, certificatesvc.ErrResultMissing):
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "That test result was not found"})
	case errors.Is(err, certificatesvc.ErrNotOwner):
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
	case errors.Is(err, certificatesvc.ErrNotCompleted):
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, certificatesvc.ErrNotEligible):
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, certificatesvc.ErrCertRevoked):
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
	default:
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not generate the certificate"})
	}
}
