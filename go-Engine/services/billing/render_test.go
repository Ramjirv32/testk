package billing

import (
	"bytes"
	"testing"
	"time"

	"gobackend/models"
)

func TestRenderInvoiceHeader(t *testing.T) {
	now := time.Now()
	inv := &models.Invoice{
		InvoiceNo: "TRU/2026-27/000001", ReceiptNo: "RCPT/2026-27/000001",
		OrderID: "x", Currency: "INR", Subtotal: 1999, Discount: 199.9,
		Taxable: 1524.66, Total: 1799.1, AmountPaid: 1799.1,
		IssuedAt: now, PaidAt: now,
		Lines:       []models.InvoiceLine{{Description: "Gold plan", Qty: 1, UnitPrice: 1999, Amount: 1999}},
		BillToLines: []string{"Student", "Chennai", "India"},
	}
	inv.Seller.CompanyName = "Top Ranking University"
	pdf, err := RenderInvoice(inv, "invoice")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("len=%d pdfAt=%d", len(pdf), bytes.Index(pdf, []byte("%PDF")))
	if bytes.Index(pdf, []byte("%PDF")) != 0 {
		t.Fatalf("header not at 0: %q", pdf[:16])
	}
}
