package qshistory

import (
	"context"
	"os"
	"testing"
	"time"

	"gobackend/config"

	"github.com/joho/godotenv"
)

func TestLiveQSHistory_EditionsAndMissingYear(t *testing.T) {
	if os.Getenv("TRU_TEST_LIVE") != "1" {
		t.Skip("set TRU_TEST_LIVE=1 to run live Mongo QS history test")
	}
	_ = godotenv.Load("../../.env")
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("mongo connect: %v", err)
	}
	defer config.DisconnectDatabase()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	repo := NewRepo(nil)
	latest, err := repo.LatestPublishedYear(ctx)
	if err != nil || latest < 2026 {
		t.Fatalf("expected latest year >= 2026, got %d (err=%v)", latest, err)
	}

	// Historical 2026 edition
	res2026, err := repo.TopN(ctx, TopNQuery{Year: 2026, Limit: 5})
	if err != nil || len(res2026.Records) != 5 {
		t.Fatalf("expected 5 records for 2026, got %d (err=%v)", len(res2026.Records), err)
	}

	// Missing future year 2035
	res2035, err := repo.TopN(ctx, TopNQuery{Year: 2035, Limit: 5})
	if err != nil || !res2035.MissingYear || len(res2035.Records) != 0 {
		t.Fatalf("expected MissingYear=true and 0 records for 2035, got %+v (err=%v)", res2035, err)
	}

	// London filter
	resLondon, err := repo.TopN(ctx, TopNQuery{Year: 2026, City: "London", Limit: 5})
	if err != nil || len(resLondon.Records) == 0 {
		t.Fatalf("expected London universities for 2026, got %d (err=%v)", len(resLondon.Records), err)
	}
}
