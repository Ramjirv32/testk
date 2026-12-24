package billing

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// FinancialYear returns the Indian financial-year label (April–March), e.g.
// 2026-27 for any date between 1 Apr 2026 and 31 Mar 2027.
func FinancialYear(t time.Time) string {
	y := t.Year()
	if t.Month() < time.April {
		y--
	}
	return fmt.Sprintf("%d-%02d", y, (y+1)%100)
}

// nextNumber atomically reserves the next sequence value for kind+FY. The
// counter key deliberately excludes the display prefix/code so changing the
// branding never resets a sequence. Output format:
//
//	<prefix>/<code>/<financial-year>/<6-digit sequence>
//
// e.g. TRU/INV/2026-27/000003. A counter per (kind, financial year) resets each
// April without reusing or skipping a number.
func nextNumber(kind, prefix, code string, at time.Time) (string, error) {
	fy := FinancialYear(at)
	key := fmt.Sprintf("%s:%s", kind, fy)

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	var counter models.Counter
	err := config.CountersCollection.FindOneAndUpdate(ctx,
		bson.M{"_id": key},
		bson.M{"$inc": bson.M{"seq": 1}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&counter)
	if err != nil {
		return "", err
	}
	prefix = strings.Trim(strings.TrimSpace(prefix), "/")
	code = strings.Trim(strings.TrimSpace(code), "/")
	if prefix == "" {
		prefix = "TRU"
	}
	if code == "" {
		return fmt.Sprintf("%s/%s/%06d", prefix, fy, counter.Seq), nil
	}
	return fmt.Sprintf("%s/%s/%s/%06d", prefix, code, fy, counter.Seq), nil
}

// NextOrderNo reserves a human-friendly order reference for the checkout.
func NextOrderNo(at time.Time) (string, error) {
	return nextNumber("order", "TRU", "ORD", at)
}
