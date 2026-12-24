package models

import "time"

// SellerInfo is the immutable snapshot of the company details printed on an
// invoice/receipt. It is copied into every invoice at issue time so later
// changes to the billing settings never rewrite historical documents.
type SellerInfo struct {
	CompanyName  string `json:"company_name" bson:"company_name"`
	LegalName    string `json:"legal_name" bson:"legal_name"`
	AddressLine1 string `json:"address_line1" bson:"address_line1"`
	AddressLine2 string `json:"address_line2" bson:"address_line2"`
	City         string `json:"city" bson:"city"`
	State        string `json:"state" bson:"state"`
	StateCode    string `json:"state_code" bson:"state_code"`
	Pincode      string `json:"pincode" bson:"pincode"`
	Country      string `json:"country" bson:"country"`
	Email        string `json:"email" bson:"email"`
	Phone        string `json:"phone" bson:"phone"`
	Website      string `json:"website" bson:"website"`
	GSTIN        string `json:"gstin" bson:"gstin"`
	PAN          string `json:"pan" bson:"pan"`
	CIN          string `json:"cin" bson:"cin"`
	SAC          string `json:"sac" bson:"sac"`
}

// BillingSettings is the single admin-editable row (id = "default") that
// drives invoice branding, numbering, tax and email behaviour.
type BillingSettings struct {
	ID               string     `json:"id" bson:"_id"`
	Seller           SellerInfo `json:"seller" bson:"seller"`
	InvoicePrefix    string     `json:"invoice_prefix" bson:"invoice_prefix"`
	ReceiptPrefix    string     `json:"receipt_prefix" bson:"receipt_prefix"`
	GSTPercent       float64    `json:"gst_percent" bson:"gst_percent"`
	PricesIncludeGST bool       `json:"prices_include_gst" bson:"prices_include_gst"`
	Currency         string     `json:"currency" bson:"currency"`
	Terms            string     `json:"terms" bson:"terms"`
	FooterNote       string     `json:"footer_note" bson:"footer_note"`
	SupportEmail     string     `json:"support_email" bson:"support_email"`
	SendEmailOnPaid  bool       `json:"send_email_on_paid" bson:"send_email_on_paid"`
	UpdatedAt        time.Time  `json:"updated_at" bson:"updated_at"`
	UpdatedBy        string     `json:"updated_by,omitempty" bson:"updated_by,omitempty"`
}

// InvoiceLine is one row of the document's item table.
type InvoiceLine struct {
	Description string  `json:"description" bson:"description"`
	Qty         int     `json:"qty" bson:"qty"`
	UnitPrice   float64 `json:"unit_price" bson:"unit_price"`
	Amount      float64 `json:"amount" bson:"amount"`
}

// Invoice is an immutable snapshot of one paid order. Both the invoice and the
// receipt PDF bytes are stored here so a re-download always returns exactly the
// document that was originally issued, even if plans or settings change later.
type Invoice struct {
	ID            string   `json:"id" bson:"_id,omitempty"`
	InvoiceNo     string   `json:"invoice_no" bson:"invoice_no"`
	ReceiptNo     string   `json:"receipt_no" bson:"receipt_no"`
	OrderID       string   `json:"order_id" bson:"order_id"`
	OrderNo       string   `json:"order_no,omitempty" bson:"order_no,omitempty"`
	UserID        string   `json:"user_id" bson:"user_id"`
	UserName      string   `json:"user_name" bson:"user_name"`
	UserEmail     string   `json:"user_email" bson:"user_email"`
	CompanyName   string   `json:"company_name,omitempty" bson:"company_name,omitempty"`
	BuyerGSTIN    string   `json:"buyer_gstin,omitempty" bson:"buyer_gstin,omitempty"`
	BillToLines   []string `json:"bill_to_lines" bson:"bill_to_lines"`
	PlaceOfSupply string   `json:"place_of_supply,omitempty" bson:"place_of_supply,omitempty"`
	TaxTreatment  string   `json:"tax_treatment,omitempty" bson:"tax_treatment,omitempty"`
	TaxNote       string   `json:"tax_note,omitempty" bson:"tax_note,omitempty"`

	Seller SellerInfo `json:"seller" bson:"seller"`

	Currency   string        `json:"currency" bson:"currency"`
	Lines      []InvoiceLine `json:"lines" bson:"lines"`
	Subtotal   float64       `json:"subtotal" bson:"subtotal"`
	Discount   float64       `json:"discount" bson:"discount"`
	Taxable    float64       `json:"taxable" bson:"taxable"`
	GSTPercent float64       `json:"gst_percent" bson:"gst_percent"`
	CGST       float64       `json:"cgst" bson:"cgst"`
	SGST       float64       `json:"sgst" bson:"sgst"`
	IGST       float64       `json:"igst" bson:"igst"`
	Total      float64       `json:"total" bson:"total"`
	AmountPaid float64       `json:"amount_paid" bson:"amount_paid"`

	Status        string    `json:"status" bson:"status"` // paid, refunded, credited
	PaymentMethod string    `json:"payment_method" bson:"payment_method"`
	IssuedAt      time.Time `json:"issued_at" bson:"issued_at"`
	PaidAt        time.Time `json:"paid_at" bson:"paid_at"`
	Notes         string    `json:"notes,omitempty" bson:"notes,omitempty"`

	InvoicePDF []byte `json:"-" bson:"invoice_pdf"`
	ReceiptPDF []byte `json:"-" bson:"receipt_pdf"`

	EmailSentAt time.Time `json:"email_sent_at,omitempty" bson:"email_sent_at,omitempty"`
	EmailError  string    `json:"email_error,omitempty" bson:"email_error,omitempty"`

	RefundedAmount float64   `json:"refunded_amount,omitempty" bson:"refunded_amount,omitempty"`
	RefundedAt     time.Time `json:"refunded_at,omitempty" bson:"refunded_at,omitempty"`
	CreditNoteNo   string    `json:"credit_note_no,omitempty" bson:"credit_note_no,omitempty"`

	CreatedAt time.Time `json:"created_at" bson:"created_at"`
}

// CreditNote records a refund against an invoice. The original invoice is never
// edited; the credit note is the audit-trail document for money returned.
type CreditNote struct {
	ID          string     `json:"id" bson:"_id,omitempty"`
	CreditNo    string     `json:"credit_no" bson:"credit_no"`
	InvoiceID   string     `json:"invoice_id" bson:"invoice_id"`
	InvoiceNo   string     `json:"invoice_no" bson:"invoice_no"`
	OrderID     string     `json:"order_id" bson:"order_id"`
	UserID      string     `json:"user_id" bson:"user_id"`
	UserName    string     `json:"user_name" bson:"user_name"`
	UserEmail   string     `json:"user_email" bson:"user_email"`
	Seller      SellerInfo `json:"seller" bson:"seller"`
	BillToLines []string   `json:"bill_to_lines" bson:"bill_to_lines"`
	Currency    string     `json:"currency" bson:"currency"`
	Amount      float64    `json:"amount" bson:"amount"`
	Reason      string     `json:"reason" bson:"reason"`
	IssuedAt    time.Time  `json:"issued_at" bson:"issued_at"`
	IssuedBy    string     `json:"issued_by" bson:"issued_by"`
	PDF         []byte     `json:"-" bson:"pdf"`
}

// Counter is the atomic sequence store for invoice / receipt / credit numbers.
type Counter struct {
	ID  string `json:"id" bson:"_id"`
	Seq int64  `json:"seq" bson:"seq"`
}

func (i Invoice) MarshalJSON() ([]byte, error) {
	type alias Invoice
	return marshalWithNullTimes(alias(i), map[string]time.Time{
		"email_sent_at": i.EmailSentAt,
		"refunded_at":   i.RefundedAt,
	})
}
