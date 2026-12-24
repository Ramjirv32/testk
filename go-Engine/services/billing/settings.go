package billing

import (
	"context"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const settingsID = "default"

// DefaultSettings returns the safe fallback used before the admin saves any
// billing settings. GST stays at 0 and no GSTIN is printed: issuing a "tax
// invoice" without a registration number is not a valid tax document, so the
// documents stay as a commercial invoice + payment receipt until configured.
func DefaultSettings() models.BillingSettings {
	return models.BillingSettings{
		ID: settingsID,
		Seller: models.SellerInfo{
			CompanyName: "Top Ranking University",
			LegalName:   "Top Ranking University",
			Country:     "India",
			Email:       "support@toprankinguniversity.com",
			Website:     "www.toprankinguniversity.com",
		},
		InvoicePrefix:    "TRU",
		ReceiptPrefix:    "RCPT",
		GSTPercent:       0,
		PricesIncludeGST: true,
		Currency:         "INR",
		Terms:            "This is a computer-generated document and does not require a physical signature.",
		SupportEmail:     "support@toprankinguniversity.com",
		SendEmailOnPaid:  true,
	}
}

// InitBilling creates the indexes the invoice flow relies on. The unique index
// on order_id is what makes issuing a document idempotent: a retried confirm
// can never produce two invoices for the same payment.
func InitBilling() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_, _ = config.InvoicesCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "order_id", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("uniq_invoice_order"),
	})
	_, _ = config.InvoicesCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "invoice_no", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("uniq_invoice_no"),
	})
	_, _ = config.InvoicesCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}},
		Options: options.Index().SetName("invoice_user_created"),
	})
	_, _ = config.CreditNotesCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "credit_no", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("uniq_credit_no"),
	})
	_, _ = config.CountersCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "_id", Value: 1}},
	})
}

// GetSettings loads the saved settings row, falling back to DefaultSettings.
func GetSettings() models.BillingSettings {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var s models.BillingSettings
	if err := config.BillingSettingsCollection.FindOne(ctx, bson.M{"_id": settingsID}).Decode(&s); err != nil {
		return DefaultSettings()
	}
	// Guard against a partially-saved row.
	def := DefaultSettings()
	if strings.TrimSpace(s.Seller.CompanyName) == "" {
		s.Seller.CompanyName = def.Seller.CompanyName
	}
	if strings.TrimSpace(s.Currency) == "" {
		s.Currency = def.Currency
	}
	if strings.TrimSpace(s.InvoicePrefix) == "" {
		s.InvoicePrefix = def.InvoicePrefix
	}
	if strings.TrimSpace(s.ReceiptPrefix) == "" {
		s.ReceiptPrefix = def.ReceiptPrefix
	}
	if strings.TrimSpace(s.SupportEmail) == "" {
		s.SupportEmail = def.SupportEmail
	}
	return s
}

// UpdateSettings validates and upserts the settings row.
func UpdateSettings(req models.BillingSettings, by string) (models.BillingSettings, error) {
	if strings.TrimSpace(req.Seller.CompanyName) == "" {
		req.Seller.CompanyName = "Top Ranking University"
	}
	req.InvoicePrefix = sanitizePrefix(req.InvoicePrefix)
	if req.InvoicePrefix == "" {
		req.InvoicePrefix = "TRU"
	}
	req.ReceiptPrefix = sanitizePrefix(req.ReceiptPrefix)
	if req.ReceiptPrefix == "" {
		req.ReceiptPrefix = "RCPT"
	}
	if req.GSTPercent < 0 {
		req.GSTPercent = 0
	}
	if req.GSTPercent > 100 {
		req.GSTPercent = 100
	}
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	if req.Currency == "" {
		req.Currency = "INR"
	}
	if strings.TrimSpace(req.SupportEmail) == "" {
		req.SupportEmail = req.Seller.Email
	}
	req.ID = settingsID
	req.UpdatedAt = time.Now().UTC()
	req.UpdatedBy = by

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_, err := config.BillingSettingsCollection.ReplaceOne(ctx, bson.M{"_id": settingsID}, req,
		options.Replace().SetUpsert(true))
	if err != nil {
		return req, err
	}
	return req, nil
}

func sanitizePrefix(v string) string {
	v = strings.ToUpper(strings.TrimSpace(v))
	var b strings.Builder
	for _, r := range v {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if len(b.String()) > 12 {
		return b.String()[:12]
	}
	return b.String()
}
