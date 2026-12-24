// Command preflight reports production-readiness warnings without changing
// anything. Run it before a release:
//
//	go run ./cmd/preflight
package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var warnings int

func warn(format string, args ...interface{}) {
	warnings++
	log.Printf("WARN  "+format, args...)
}

func ok(format string, args ...interface{}) { log.Printf("ok    "+format, args...) }

func main() {
	_ = godotenv.Load()
	if err := config.ConnectDatabase(); err != nil {
		log.Fatal(err)
	}
	defer config.DisconnectDatabase()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// SMTP identity.
	smtp := strings.ToLower(strings.TrimSpace(os.Getenv("SMTP_EMAIL")))
	switch {
	case smtp == "":
		warn("SMTP_EMAIL is not set")
	case strings.Contains(smtp, "gmail.com") || strings.Contains(smtp, "yahoo."):
		warn("SMTP_EMAIL looks personal (%s); use a domain billing address", smtp)
	default:
		ok("SMTP_EMAIL %s", smtp)
	}
	if strings.TrimSpace(os.Getenv("SMTP_FROM_NAME")) == "" {
		warn("SMTP_FROM_NAME is empty (defaults to TRU)")
	}

	// Public URL used by emails/PDFs.
	public := strings.TrimSpace(os.Getenv("PUBLIC_SITE_URL"))
	if public == "" {
		public = strings.TrimSpace(os.Getenv("FRONTEND_URL"))
	}
	if public == "" || strings.Contains(public, "localhost") || strings.Contains(public, "127.0.0.1") {
		warn("PUBLIC_SITE_URL/FRONTEND_URL is empty or localhost (%q); emails will link to production default", public)
	} else {
		ok("public URL %s", public)
	}

	// Billing seller details.
	var settings models.BillingSettings
	if err := config.BillingSettingsCollection.FindOne(ctx, bson.M{"_id": "default"}).Decode(&settings); err != nil {
		warn("billing settings could not be read: %v", err)
	} else {
		s := settings.Seller
		if strings.Contains(strings.ToUpper(s.GSTIN), "AABCT1234F") {
			warn("GSTIN still looks like the dummy value (%s)", s.GSTIN)
		} else {
			ok("GSTIN %s", s.GSTIN)
		}
		if strings.Contains(strings.ToUpper(s.PAN), "AABCT1234F") {
			warn("PAN still looks like the dummy value (%s)", s.PAN)
		}
		if strings.Contains(strings.ToUpper(s.CIN), "PTC123456") {
			warn("CIN still looks like the dummy value (%s)", s.CIN)
		}
		if strings.Contains(s.Phone, "4000 1234") || strings.Contains(s.AddressLine2, "Near Industrial Estate") {
			warn("seller phone/address still looks like demo data")
		}
		if s.Website != "" && !strings.HasPrefix(s.Website, "http") {
			warn("seller website lacks scheme: %s", s.Website)
		}
	}

	// Content gaps that are visible to users.
	if n, _ := config.BlogsCollection.CountDocuments(ctx, bson.M{}); n == 0 {
		warn("blogs collection is empty; public blog pages show the empty state")
	} else {
		ok("blogs %d", n)
	}
	// The canonical data contract is the 12-section schema: the summary lives in
	// files["overview.json"].overview.about (and .summary). Importers flatten it
	// to top-level about/summary for convenience, so either location counts.
	missingOverview, err := countCollegesWithoutOverview(ctx)
	if err != nil {
		warn("could not check college overview coverage: %v", err)
	} else if missingOverview > 0 {
		warn("%d approved colleges have no overview section (files[\"overview.json\"].overview.about) — data gap", missingOverview)
	}

	// Stale pending orders.
	stale, _ := config.SubscriptionOrdersCollection.CountDocuments(ctx, bson.M{
		"status": "pending", "created_at": bson.M{"$lt": time.Now().UTC().Add(-45 * time.Minute)},
	})
	if stale > 0 {
		warn("%d stale pending orders (will expire on next read)", stale)
	}

	if warnings == 0 {
		log.Printf("preflight: no warnings")
	} else {
		log.Printf("preflight: %d warning(s)", warnings)
	}
}

// countCollegesWithoutOverview walks approved colleges and reports the ones
// with no usable overview text in either the flattened top-level fields or the
// canonical files["overview.json"].overview.about/summary.
func countCollegesWithoutOverview(ctx context.Context) (int64, error) {
	cur, err := config.CollegeCollection.Find(ctx, bson.M{"approval_status": "approved"},
		options.Find().SetProjection(bson.M{"about": 1, "summary": 1, "files": 1}))
	if err != nil {
		return 0, err
	}
	defer cur.Close(ctx)

	var missing int64
	for cur.Next(ctx) {
		var doc bson.M
		if cur.Decode(&doc) != nil {
			continue
		}
		if hasOverviewText(doc) {
			continue
		}
		missing++
	}
	return missing, cur.Err()
}

func hasOverviewText(doc bson.M) bool {
	if nonEmptyText(doc["about"]) || nonEmptyText(doc["summary"]) {
		return true
	}
	files, ok := doc["files"].(bson.M)
	if !ok {
		return false
	}
	raw, ok := files["overview.json"]
	if !ok {
		return false
	}
	overviewFile, ok := raw.(bson.M)
	if !ok {
		return false
	}
	if nonEmptyText(overviewFile["about"]) || nonEmptyText(overviewFile["summary"]) {
		return true
	}
	inner, ok := overviewFile["overview"].(bson.M)
	if !ok {
		return false
	}
	return nonEmptyText(inner["about"]) || nonEmptyText(inner["summary"])
}

func nonEmptyText(v interface{}) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}
