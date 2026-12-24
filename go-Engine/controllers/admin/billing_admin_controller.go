package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"gobackend/models"
	billingsvc "gobackend/services/billing"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// AdminListInvoices — GET /api/admin/invoices
func AdminListInvoices(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 200)
	q := r.URL.Query()
	rows, total, err := billingsvc.ListAdmin(p.Query, strings.TrimSpace(q.Get("status")),
		strings.TrimSpace(q.Get("from")), strings.TrimSpace(q.Get("to")), p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load invoices"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(
		map[string]interface{}{"count": len(rows), "invoices": rows}, total, p))
}

// AdminGetInvoice — GET /api/admin/invoices/{id}
func AdminGetInvoice(w http.ResponseWriter, r *http.Request) {
	inv, err := billingsvc.GetByID(mux.Vars(r)["id"], "")
	if err != nil {
		respondInvoiceError(w, err)
		return
	}
	notes, _ := billingsvc.ListCreditNotes(inv.ID)
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"invoice":      inv,
		"credit_notes": notes,
	})
}

// AdminDownloadInvoice — GET /api/admin/invoices/{id}/download?kind=invoice|receipt
func AdminDownloadInvoice(w http.ResponseWriter, r *http.Request) {
	inv, err := billingsvc.GetByID(mux.Vars(r)["id"], "")
	if err != nil {
		respondInvoiceError(w, err)
		return
	}
	serveInvoicePDF(w, r, inv)
}

// AdminDownloadCreditNote — GET /api/admin/credit-notes/{id}/download
func AdminDownloadCreditNote(w http.ResponseWriter, r *http.Request) {
	cn, err := billingsvc.GetCreditNote(mux.Vars(r)["id"])
	if err != nil {
		respondInvoiceError(w, err)
		return
	}
	servePDF(w, fmt.Sprintf("CreditNote-%s.pdf", strings.ReplaceAll(cn.CreditNo, "/", "-")), cn.PDF)
}

// AdminResendInvoice — POST /api/admin/invoices/{id}/resend
func AdminResendInvoice(w http.ResponseWriter, r *http.Request) {
	if err := billingsvc.ResendEmail(mux.Vars(r)["id"]); err != nil {
		// A missing invoice is a 404; only a genuine mail failure is a 502.
		if errors.Is(err, billingsvc.ErrInvoiceNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Invoice and receipt emailed to the student."})
}

// AdminGetPaymentInvoice — GET /api/admin/payments/{id}/invoice
func AdminGetPaymentInvoice(w http.ResponseWriter, r *http.Request) {
	inv, err := billingsvc.GetByOrderID(mux.Vars(r)["id"])
	if err != nil {
		respondInvoiceError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"invoice": inv})
}

// AdminIssueInvoice — POST /api/admin/payments/{id}/invoice
func AdminIssueInvoice(w http.ResponseWriter, r *http.Request) {
	inv, err := billingsvc.EnsureForOrder(mux.Vars(r)["id"])
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Invoice ready.", "invoice": inv})
}

// AdminRegenerateInvoice — POST /api/admin/invoices/{id}/regenerate
func AdminRegenerateInvoice(w http.ResponseWriter, r *http.Request) {
	inv, err := billingsvc.Regenerate(mux.Vars(r)["id"])
	if err != nil {
		respondInvoiceError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Document regenerated.", "invoice": inv})
}

// AdminGetBillingSettings — GET /api/admin/billing-settings
func AdminGetBillingSettings(w http.ResponseWriter, r *http.Request) {
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"settings": billingsvc.GetSettings()})
}

// AdminUpdateBillingSettings — PUT /api/admin/billing-settings
func AdminUpdateBillingSettings(w http.ResponseWriter, r *http.Request) {
	var req models.BillingSettings
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	by := r.Header.Get("X-User-Email")
	saved, err := billingsvc.UpdateSettings(req, by)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save billing settings"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message":  "Billing settings saved.",
		"settings": saved,
	})
}

// AdminInvoicePreviewPDF — GET /api/admin/invoices/preview?kind=invoice|receipt
// Renders a sample document from the current settings so an admin can see the
// design before the first real payment.
func AdminInvoicePreviewPDF(w http.ResponseWriter, r *http.Request) {
	settings := billingsvc.GetSettings()
	now := time.Now().UTC()
	inv := &models.Invoice{
		InvoiceNo:     settings.InvoicePrefix + "/" + billingsvc.FinancialYear(now) + "/000001",
		ReceiptNo:     settings.ReceiptPrefix + "/" + billingsvc.FinancialYear(now) + "/000001",
		OrderID:       "preview",
		UserName:      "Preview Student",
		UserEmail:     "student@example.com",
		BillToLines:   []string{"Preview Student", "12 Example Street", "Chennai, Tamil Nadu 600001", "India", "student@example.com"},
		Seller:        settings.Seller,
		Currency:      settings.Currency,
		Lines:         []models.InvoiceLine{{Description: "Sample Plan — 12 months subscription", Qty: 1, UnitPrice: 1999, Amount: 1999}},
		Subtotal:      1999,
		Discount:      199.9,
		Taxable:       1524.66,
		GSTPercent:    0,
		Total:         1799.1,
		AmountPaid:    1799.1,
		Status:        "paid",
		PaymentMethod: "mock",
		IssuedAt:      now,
		PaidAt:        now,
		Notes:         settings.Terms,
	}
	if strings.TrimSpace(settings.Seller.GSTIN) != "" {
		inv.GSTPercent = settings.GSTPercent
		if inv.GSTPercent > 0 {
			// Preview mirrors real invoices: GST-inclusive totals, split equally
			// between CGST and SGST for an intra-state supply.
			inv.Taxable = math.Round(inv.Total/(1+inv.GSTPercent/100)*100) / 100
			tax := math.Round((inv.Total-inv.Taxable)*100) / 100
			inv.CGST = math.Round(tax/2*100) / 100
			inv.SGST = math.Round((tax-inv.CGST)*100) / 100
		}
	}
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "invoice"
	}
	pdfBytes, err := billingsvc.RenderInvoice(inv, kind)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not render preview"})
		return
	}
	servePDF(w, "TRU-"+kind+"-preview.pdf", pdfBytes)
}

func serveInvoicePDF(w http.ResponseWriter, r *http.Request, inv *models.Invoice) {
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	if kind == "" {
		kind = "invoice"
	}
	var data []byte
	var name string
	if kind == "receipt" {
		data = inv.ReceiptPDF
		name = "Receipt-" + strings.ReplaceAll(inv.ReceiptNo, "/", "-") + ".pdf"
	} else {
		data = inv.InvoicePDF
		name = "Invoice-" + strings.ReplaceAll(inv.InvoiceNo, "/", "-") + ".pdf"
	}
	if len(data) == 0 {
		// Older rows or a failed render: regenerate from the stored snapshot
		// (still immutable because every field is persisted on the invoice).
		if bytesPDF, err := billingsvc.RenderInvoice(inv, kind); err == nil {
			data = bytesPDF
		}
	}
	if len(data) == 0 {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Document not available"})
		return
	}
	servePDF(w, name, data)
}

func servePDF(w http.ResponseWriter, filename string, data []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func respondInvoiceError(w http.ResponseWriter, err error) {
	if errors.Is(err, billingsvc.ErrInvoiceNotFound) {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the invoice"})
}
