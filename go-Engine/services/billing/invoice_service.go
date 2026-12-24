package billing

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/messaging"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrInvoiceNotFound = errors.New("invoice not found")
	ErrInvoiceExists   = errors.New("an invoice already exists for this order")
)

func newID() string { return primitive.NewObjectID().Hex() }

// IssueForOrder creates the invoice + receipt for a paid order. It is
// idempotent: the unique index on order_id plus the existing-document check
// mean a retried payment confirmation can never issue duplicate documents.
func IssueForOrder(order *models.SubscriptionOrder) (*models.Invoice, error) {
	if order == nil {
		return nil, errors.New("missing order")
	}
	if existing, err := GetByOrderID(order.ID); err == nil {
		return existing, nil
	}

	settings := GetSettings()
	now := time.Now().UTC()
	issuedAt := order.PaidAt
	if issuedAt.IsZero() {
		issuedAt = now
	}

	// Resolve the gross plan price so the document can show a discount line.
	gross := order.Amount
	description := order.PlanName + " subscription"
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var plan models.SubscriptionDetail
	if err := config.SubscriptionDetailsCollection.FindOne(ctx, bson.M{"_id": order.PlanID}).Decode(&plan); err == nil {
		if plan.PlanAmount > 0 {
			gross = plan.PlanAmount
		}
		if plan.PlanDuration > 0 {
			unit := "months"
			if strings.EqualFold(plan.DurationType, "days") {
				unit = "days"
			} else if strings.EqualFold(plan.DurationType, "years") {
				unit = "years"
			}
			description = fmt.Sprintf("%s — %d %s subscription", order.PlanName, plan.PlanDuration, unit)
		}
	}
	if order.ChangeType == "upgrade" && order.FromPlanName != "" {
		description += fmt.Sprintf(" (upgrade from %s)", order.FromPlanName)
	}
	gross = round2(gross)
	discount := round2(gross - order.Amount)
	if discount < 0 {
		// A plan price that changed downward after checkout must never produce a
		// negative discount on the document.
		gross = order.Amount
		discount = 0
	}

	total := round2(order.Amount)
	gstPct := settings.GSTPercent
	if strings.TrimSpace(settings.Seller.GSTIN) == "" {
		gstPct = 0 // never print tax without a GST registration number
	}
	taxCtx := resolveTaxContext(order)
	if taxCtx.Export && !exportZeroRated() {
		// Finance has not confirmed zero-rating: keep the invoice untaxed but
		// flag it for review instead of guessing CGST/SGST.
		taxCtx.Undetermined = true
	}
	if taxCtx.Export {
		// Export of services is zero-rated. Never split CGST/SGST for a
		// non-Indian place of supply.
		gstPct = 0
	}
	taxable := total
	var tax float64
	if gstPct > 0 {
		if settings.PricesIncludeGST {
			taxable = round2(total / (1 + gstPct/100))
			tax = round2(total - taxable)
		} else {
			taxable = total
			tax = round2(total * gstPct / 100)
			total = round2(total + tax)
		}
	}
	var cgst, sgst, igst float64
	if tax > 0 && !taxCtx.Export {
		if taxCtx.InterState {
			igst = tax
		} else {
			cgst = round2(tax / 2)
			sgst = round2(tax - cgst)
		}
	}

	billTo := billToLines(order)
	userName := strings.TrimSpace(order.UserName)
	if userName == "" && len(billTo) > 0 {
		userName = billTo[0]
	}

	invoiceNo, err := nextNumber("invoice", settings.InvoicePrefix, "INV", issuedAt)
	if err != nil {
		return nil, err
	}
	receiptNo, err := nextNumber("receipt", settings.InvoicePrefix, "RCPT", issuedAt)
	if err != nil {
		return nil, err
	}

	inv := &models.Invoice{
		ID:            newID(),
		InvoiceNo:     invoiceNo,
		ReceiptNo:     receiptNo,
		OrderID:       order.ID,
		OrderNo:       order.OrderNo,
		UserID:        order.UserID,
		UserName:      userName,
		UserEmail:     order.UserEmail,
		BillToLines:   billTo,
		PlaceOfSupply: taxCtx.PlaceOfSupply,
		TaxTreatment:  taxCtx.Treatment(),
		TaxNote:       taxCtx.Note(),
		Seller:        settings.Seller,
		Currency:      firstNonEmpty(order.Currency, settings.Currency, "INR"),
		Lines: []models.InvoiceLine{{
			Description: description,
			Qty:         1,
			UnitPrice:   gross,
			Amount:      gross,
		}},
		Subtotal:      gross,
		Discount:      discount,
		Taxable:       taxable,
		GSTPercent:    gstPct,
		CGST:          cgst,
		SGST:          sgst,
		IGST:          igst,
		Total:         total,
		AmountPaid:    total,
		Status:        "paid",
		PaymentMethod: firstNonEmpty(order.PaymentMethod, "manual"),
		IssuedAt:      issuedAt,
		PaidAt:        order.PaidAt,
		Notes:         settings.Terms,
		CreatedAt:     now,
	}
	if inv.PaidAt.IsZero() {
		inv.PaidAt = issuedAt
	}

	invoicePDF, err := RenderInvoice(inv, "invoice")
	if err != nil {
		return nil, err
	}
	receiptPDF, err := RenderInvoice(inv, "receipt")
	if err != nil {
		return nil, err
	}
	inv.InvoicePDF = invoicePDF
	inv.ReceiptPDF = receiptPDF

	if _, err := config.InvoicesCollection.InsertOne(ctx, inv); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			if existing, getErr := GetByOrderID(order.ID); getErr == nil {
				return existing, nil
			}
		}
		return nil, err
	}

	if settings.SendEmailOnPaid && strings.TrimSpace(order.UserEmail) != "" {
		go sendInvoiceEmail(inv)
	}
	return inv, nil
}

func sendInvoiceEmail(inv *models.Invoice) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("invoice email panic: %v", r)
		}
	}()
	svc := messaging.NewEmailService()
	err := svc.SendPaymentReceiptEmail(inv.UserEmail, inv.UserName, inv.InvoiceNo, inv.ReceiptNo,
		PlanDescription(inv), Money(inv.Currency, inv.AmountPaid), inv.InvoicePDF, inv.ReceiptPDF)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	update := bson.M{"email_error": ""}
	if err != nil {
		update["email_error"] = err.Error()
		log.Printf("invoice %s email failed: %v", inv.InvoiceNo, err)
	} else {
		update["email_sent_at"] = time.Now().UTC()
	}
	_, _ = config.InvoicesCollection.UpdateOne(ctx, bson.M{"_id": inv.ID}, bson.M{"$set": update})
}

// PlanDescription returns the first line item description (used in emails).
func PlanDescription(inv *models.Invoice) string {
	if len(inv.Lines) > 0 {
		return inv.Lines[0].Description
	}
	return "Subscription payment"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// taxContext is the resolved place of supply for an order. Country and state
// are read explicitly instead of being guessed from a free-text bill-to line.
type taxContext struct {
	Country       string
	State         string
	Export        bool
	InterState    bool
	Undetermined  bool
	PlaceOfSupply string
}

func (t taxContext) Treatment() string {
	switch {
	case t.Undetermined:
		return "undetermined"
	case t.Export:
		return "export"
	case t.InterState:
		return "inter_state"
	default:
		return "intra_state"
	}
}

func (t taxContext) Note() string {
	switch {
	case t.Export:
		return "Export of services — zero rated (place of supply outside India)."
	case t.Undetermined:
		return "Tax treatment could not be determined from the buyer profile; review before filing."
	default:
		return ""
	}
}

func exportZeroRated() bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv("GST_EXPORT_ZERO_RATED")))
	return value == "" || value == "1" || value == "true" || value == "yes"
}

func resolveTaxContext(order *models.SubscriptionOrder) taxContext {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	country, state := "", ""
	var profile models.StudentProfile
	if err := config.StudentProfilesCollection.FindOne(ctx, bson.M{"user_id": order.UserID}).Decode(&profile); err == nil {
		country = strings.TrimSpace(profile.Country)
		state = strings.TrimSpace(profile.State)
	}
	if country == "" {
		var user models.User
		if err := config.UserCollection.FindOne(ctx, bson.M{"_id": order.UserID}).Decode(&user); err == nil {
			country = strings.TrimSpace(user.Country)
		}
	}
	if country == "" {
		country = "India" // domestic default for legacy profiles
	}

	var seller models.BillingSettings
	_ = config.BillingSettingsCollection.FindOne(ctx, bson.M{"_id": "default"}).Decode(&seller)
	sellerState := strings.TrimSpace(seller.Seller.State)
	if sellerState == "" {
		sellerState = "Tamil Nadu"
	}

	tc := taxContext{Country: country, State: state}
	if !strings.EqualFold(country, "India") {
		tc.Export = true
		tc.PlaceOfSupply = country
		return tc
	}
	if state == "" {
		// Domestic buyer without a state: the honest place of supply is the
		// seller's state, which keeps the invoice intra-state rather than
		// silently treating it as inter-state.
		state = sellerState
	}
	tc.State = state
	tc.InterState = !strings.EqualFold(state, sellerState)
	tc.PlaceOfSupply = state
	return tc
}

// billToLines builds the buyer block from the user + profile snapshot.
func billToLines(order *models.SubscriptionOrder) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var lines []string
	name := strings.TrimSpace(order.UserName)
	var profile models.StudentProfile
	if err := config.StudentProfilesCollection.FindOne(ctx, bson.M{"user_id": order.UserID}).Decode(&profile); err == nil {
		if name == "" {
			name = strings.TrimSpace(profile.FullName)
		}
		if profile.Address != "" {
			lines = append(lines, profile.Address)
		}
		locality := strings.TrimSpace(strings.Join(nonEmpty([]string{profile.City, profile.State, profile.PostalCode}), ", "))
		if locality != "" {
			lines = append(lines, locality)
		}
		if profile.Country != "" {
			lines = append(lines, profile.Country)
		}
	}
	if name == "" {
		name = order.UserEmail
	}
	out := []string{name}
	out = append(out, lines...)
	if order.UserEmail != "" {
		out = append(out, order.UserEmail)
	}
	return out
}

// GetByOrderID returns the invoice already issued for an order.
func GetByOrderID(orderID string) (*models.Invoice, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var inv models.Invoice
	if err := config.InvoicesCollection.FindOne(ctx, bson.M{"order_id": orderID}).Decode(&inv); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrInvoiceNotFound
		}
		return nil, err
	}
	return &inv, nil
}

// GetByID returns an invoice scoped to the owner when userID is non-empty.
func GetByID(id, userID string) (*models.Invoice, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	filter := bson.M{"_id": id}
	if userID != "" {
		filter["user_id"] = userID
	}
	var inv models.Invoice
	if err := config.InvoicesCollection.FindOne(ctx, filter).Decode(&inv); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrInvoiceNotFound
		}
		return nil, err
	}
	return &inv, nil
}

// ListForUser returns the student's own documents, newest first.
func ListForUser(userID string) ([]models.Invoice, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cur, err := config.InvoicesCollection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(200))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := make([]models.Invoice, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAdmin powers the admin invoices table with opt-in pagination.
func ListAdmin(query, status, fromStr, toStr string, page, limit int) ([]models.Invoice, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	filter := bson.M{}
	if status != "" {
		filter["status"] = status
	}
	if fromStr != "" || toStr != "" {
		rng := bson.M{}
		if from, err := time.Parse("2006-01-02", fromStr); err == nil {
			rng["$gte"] = from
		}
		if to, err := time.Parse("2006-01-02", toStr); err == nil {
			rng["$lte"] = to.Add(24*time.Hour - time.Second)
		}
		if len(rng) > 0 {
			filter["created_at"] = rng
		}
	}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["$or"] = []bson.M{
			{"invoice_no": rx}, {"receipt_no": rx}, {"user_email": rx},
			{"user_name": rx}, {"order_id": rx}, {"status": rx},
		}
	}
	total, err := config.InvoicesCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	cur, err := config.InvoicesCollection.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).SetLimit(int64(limit)).
			SetProjection(bson.M{"invoice_pdf": 0, "receipt_pdf": 0}))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	out := make([]models.Invoice, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// Refund registers a refund against the invoice for an order, issues a credit
// note and marks the invoice refunded. Money movement itself is out of scope
// (there is no gateway yet); this is the compliant bookkeeping record.
func Refund(orderID string, amount float64, reason, by string) (*models.CreditNote, error) {
	inv, err := GetByOrderID(orderID)
	if err != nil {
		return nil, err
	}
	amount = round2(amount)
	remaining := round2(inv.AmountPaid - inv.RefundedAmount)
	if remaining < 0 {
		remaining = 0
	}
	if amount <= 0 || amount > remaining {
		return nil, errors.New("refund amount must be between 0 and the amount still refundable")
	}

	settings := GetSettings()
	now := time.Now().UTC()
	creditNo, err := nextNumber("credit", "TRU", "CN", now)
	if err != nil {
		return nil, err
	}
	cn := &models.CreditNote{
		ID:          newID(),
		CreditNo:    creditNo,
		InvoiceID:   inv.ID,
		InvoiceNo:   inv.InvoiceNo,
		OrderID:     inv.OrderID,
		UserID:      inv.UserID,
		UserName:    inv.UserName,
		UserEmail:   inv.UserEmail,
		Seller:      settings.Seller,
		BillToLines: inv.BillToLines,
		Currency:    inv.Currency,
		Amount:      round2(amount),
		Reason:      strings.TrimSpace(reason),
		IssuedAt:    now,
		IssuedBy:    by,
	}
	pdfBytes, err := RenderCreditNote(cn)
	if err != nil {
		return nil, err
	}
	cn.PDF = pdfBytes

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := config.CreditNotesCollection.InsertOne(ctx, cn); err != nil {
		return nil, err
	}
	// Accumulate atomically so two concurrent credit notes cannot overwrite
	// each other's refunded_amount (which would leave a fully-refunded invoice
	// looking partially refunded).
	_, err = config.InvoicesCollection.UpdateOne(ctx,
		bson.M{
			"_id": inv.ID,
			"$expr": bson.M{"$lte": bson.A{
				bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$refunded_amount", 0}}, cn.Amount}},
				"$amount_paid",
			}},
		},
		mongo.Pipeline{
			{{Key: "$set", Value: bson.M{
				"refunded_amount": bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$refunded_amount", 0}}, cn.Amount}},
				"refunded_at":     now,
				"credit_note_no":  cn.CreditNo,
			}}},
			{{Key: "$set", Value: bson.M{
				"status": bson.M{"$cond": bson.A{
					bson.M{"$gte": bson.A{"$refunded_amount", "$amount_paid"}},
					"refunded",
					"partially_refunded",
				}},
			}}},
		})
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(cn.UserEmail) != "" {
		go func() {
			svc := messaging.NewEmailService()
			_ = svc.SendCreditNoteEmail(cn.UserEmail, cn.UserName, cn.CreditNo, Money(cn.Currency, cn.Amount), cn.Reason, cn.PDF)
		}()
	}
	return cn, nil
}

// ResendEmail re-sends the invoice + receipt to the student.
func ResendEmail(id string) error {
	inv, err := GetByID(id, "")
	if err != nil {
		return err
	}
	if strings.TrimSpace(inv.UserEmail) == "" {
		return errors.New("this invoice has no email address")
	}
	svc := messaging.NewEmailService()
	if err := svc.SendPaymentReceiptEmail(inv.UserEmail, inv.UserName, inv.InvoiceNo, inv.ReceiptNo,
		PlanDescription(inv), Money(inv.Currency, inv.AmountPaid), inv.InvoicePDF, inv.ReceiptPDF); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = config.InvoicesCollection.UpdateOne(ctx, bson.M{"_id": inv.ID},
		bson.M{"$set": bson.M{"email_sent_at": time.Now().UTC(), "email_error": ""}})
	return nil
}

// ListCreditNotes returns the credit notes for an invoice.
func ListCreditNotes(invoiceID string) ([]models.CreditNote, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cur, err := config.CreditNotesCollection.Find(ctx, bson.M{"invoice_id": invoiceID},
		options.Find().SetSort(bson.D{{Key: "issued_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := make([]models.CreditNote, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetCreditNote loads one credit note for download.
func GetCreditNote(id string) (*models.CreditNote, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var cn models.CreditNote
	if err := config.CreditNotesCollection.FindOne(ctx, bson.M{"_id": id}).Decode(&cn); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrInvoiceNotFound
		}
		return nil, err
	}
	return &cn, nil
}

// EnsureForOrder loads an order and issues its documents if missing. Used by
// the admin "Create invoice" action for payments recorded before this feature.
func EnsureForOrder(orderID string) (*models.Invoice, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var order models.SubscriptionOrder
	if err := config.SubscriptionOrdersCollection.FindOne(ctx, bson.M{"_id": orderID}).Decode(&order); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrInvoiceNotFound
		}
		return nil, err
	}
	// A partial refund is still an invoiced order: the refund flow updates the
	// order status before it ensures the invoice exists, so excluding this
	// state silently dropped the first credit note for legacy orders.
	switch order.Status {
	case "paid", "partially_refunded", "refunded":
	default:
		return nil, errors.New("only paid orders can be invoiced")
	}
	return IssueForOrder(&order)
}

// Regenerate re-renders the PDFs from the stored snapshot (for example after a
// branding change). Numbers and amounts never change.
func Regenerate(id string) (*models.Invoice, error) {
	inv, err := GetByID(id, "")
	if err != nil {
		return nil, err
	}
	invoicePDF, err := RenderInvoice(inv, "invoice")
	if err != nil {
		return nil, err
	}
	receiptPDF, err := RenderInvoice(inv, "receipt")
	if err != nil {
		return nil, err
	}
	inv.InvoicePDF = invoicePDF
	inv.ReceiptPDF = receiptPDF
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_, err = config.InvoicesCollection.UpdateOne(ctx, bson.M{"_id": inv.ID},
		bson.M{"$set": bson.M{"invoice_pdf": invoicePDF, "receipt_pdf": receiptPDF}})
	if err != nil {
		return nil, err
	}
	return inv, nil
}
