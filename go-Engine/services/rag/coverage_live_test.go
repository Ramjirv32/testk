package rag

import (
	"context"
	"os"
	"testing"

	"gobackend/config"
)

func TestLiveQdrantCoverage(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)

	settings := LoadSettings()
	points, err := CollectionPoints(context.Background(), settings)
	if err != nil {
		t.Fatalf("qdrant points: %v", err)
	}
	if points <= 0 {
		t.Fatalf("qdrant collection has no points")
	}
	if !CoverageOK(context.Background(), settings) {
		t.Fatalf("qdrant coverage is incomplete: %d points", points)
	}
}
