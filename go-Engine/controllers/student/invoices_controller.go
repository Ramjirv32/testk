package student

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	billingsvc "gobackend/services/billing"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// ListInvoices — GET /api/subscription/invoices
func ListInvoices(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	rows, err := billingsvc.ListForUser(id)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load your invoices"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(rows), "invoices": rows})
}

// DownloadInvoice — GET /api/subscription/invoices/{id}/download?kind=invoice|receipt
func DownloadInvoice(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	inv, err := billingsvc.GetByID(mux.Vars(r)["id"], id)
	if err != nil {
		if errors.Is(err, billingsvc.ErrInvoiceNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Invoice not found"})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the invoice"})
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	var data []byte
	var name string
	if kind == "receipt" {
		data = inv.ReceiptPDF
		name = "Receipt-" + strings.ReplaceAll(inv.ReceiptNo, "/", "-") + ".pdf"
	} else {
		kind = "invoice"
		data = inv.InvoicePDF
		name = "Invoice-" + strings.ReplaceAll(inv.InvoiceNo, "/", "-") + ".pdf"
	}
	if len(data) == 0 {
		if regenerated, err := billingsvc.RenderInvoice(inv, kind); err == nil {
			data = regenerated
		}
	}
	if len(data) == 0 {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Document not available"})
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
