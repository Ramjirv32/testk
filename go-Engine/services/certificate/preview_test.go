package certificate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// TestRenderPreviews writes one PDF per test type so the layout can be eyeballed
// with a PDF rasteriser. Gated: TRU_TEST_MONGO=1.
func TestRenderPreviews(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to render certificate previews")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)

	outDir := "/tmp/opencode/certs"
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		file     string
		slug     string
		testName string
		resultID string
	}{
		{"mbti", "mbti", "MBTI Personality Assessment", "6b0d3932227f0ee99f5567bd"},
		{"cognitive", "cognitive", "Cognitive Ability Test", "6b09308ac754cb6eb5acb9b7"},
		{"psychometric", "psychometric", "Psychometric Assessment", "6b0a506d9ee214d18e2dbb05"},
		{"pescio", "pescio", "PESCIO Career Assessment", "6b0d2994dd98022035622059"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	for _, tc := range cases {
		meta, ok := tests[tc.slug]
		if !ok {
			t.Fatalf("%s: unknown test", tc.slug)
		}

		var doc bson.M
		if err := config.TruDB.Collection(meta.collection).FindOne(ctx, resultFilter(tc.resultID)).Decode(&doc); err != nil {
			// Seed data changes over time; a missing fixture must not fail the build.
			t.Logf("%s: fixture %s not found, skipping", tc.slug, tc.resultID)
			continue
		}
		writePreview(t, outDir, tc.file, tc.slug, tc.testName, doc)
	}

	// Behavioral has no stored result yet: prove the template handles it.
	behavioral := bson.M{
		"name":             "Aravind Subramanian Krishnamurthy",
		"total_score":      42,
		"max_score":        50,
		"percentage":       84.0,
		"total_time_spent": 870,
		"is_completed":     true,
		"completed_at":     primitive.NewDateTimeFromTime(time.Now()),
		"interpretation":   "Consistent, collaborative and highly reliable under time pressure.",
	}
	writePreview(t, outDir, "behavioral", "behavioral", "Behavioral Assessment", behavioral)

	// A long name must not collide with the frame.
	longName := bson.M{
		"name":             "Lakshmi Narayanan Venkataraman Subramaniam Iyer",
		"total_score":      75,
		"max_score":        75,
		"percentage":       100.0,
		"total_time_spent": 500,
		"is_completed":     true,
		"completed_at":     primitive.NewDateTimeFromTime(time.Now()),
	}
	writePreview(t, outDir, "longname", "psychometric", "Psychometric Assessment", longName)
}

func writePreview(t *testing.T, dir, file, slug, testName string, doc bson.M) {
	t.Helper()

	score := asInt(firstValue(doc, "total_score", "score"))
	maxScore := asInt(doc["max_score"])
	pct := asFloat(doc["percentage"])
	if pct == 0 && maxScore > 0 {
		pct = float64(score) / float64(maxScore) * 100
	}

	completed := doc["completed_at"]
	var issued time.Time
	if dt, ok := completed.(primitive.DateTime); ok && dt.Time().Year() > 2000 {
		issued = dt.Time()
	} else {
		issued = time.Now()
	}

	// Mirror Issue(): result documents often store the email in the name field,
	// so the account's display name wins.
	name := asString(doc["name"])
	if strings.TrimSpace(name) == "" || strings.Contains(name, "@") {
		if owner := asString(doc["user_id"]); owner != "" {
			var user models.User
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := config.UserCollection.FindOne(ctx, bson.M{"_id": owner}).Decode(&user); err == nil && strings.TrimSpace(user.Name) != "" {
				name = user.Name
			}
			cancel()
		}
	}

	cert := &models.Certificate{
		CertNo:     "TRU-CERT-2026-27-000004",
		UserName:   name,
		TestSlug:   slug,
		TestName:   testName,
		Outcome:    deriveOutcome(slug, doc, pct),
		Details:    detailsFor(slug, doc),
		Score:      score,
		MaxScore:   maxScore,
		Percentage: round1(pct),
		IssuedAt:   issued,
	}
	if cert.UserName == "" {
		cert.UserName = "Student"
	}

	pdf, err := Render(cert)
	if err != nil {
		t.Fatalf("%s: render: %v", file, err)
	}
	path := filepath.Join(dir, file+".pdf")
	if err := os.WriteFile(path, pdf, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%s -> %s (%d bytes, %d details)", file, path, len(pdf), len(cert.Details))
}
