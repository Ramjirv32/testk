package studentsvc

import (
	"context"
	"os"
	"testing"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
)

// TestHighlightsPerCollege prints the "at a glance" panel for every college so
// the availability rules can be checked against the real catalogue.
func TestHighlightsPerCollege(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to inspect the catalogue")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cur, err := config.CollegeCollection.Find(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	var docs []map[string]interface{}
	if err := cur.All(ctx, &docs); err != nil {
		t.Fatal(err)
	}

	for _, doc := range docs {
		name := str(doc["college_name"])
		items := highlightsFor(doc)
		if len(items) > 5 {
			t.Fatalf("%s: %d highlights, max is 5", name, len(items))
		}
		line := ""
		for _, h := range items {
			line += " | " + h.Label + "=" + h.Value
		}
		t.Logf("%-38s %d%s", name, len(items), line)
	}
}

func TestHumanInt(t *testing.T) {
	cases := map[int]string{0: "0", 7: "7", 999: "999", 1000: "1,000", 1700: "1,700", 39916: "39,916", 1234567: "1,234,567"}
	for in, want := range cases {
		if got := humanInt(in); got != want {
			t.Fatalf("humanInt(%d) = %q want %q", in, got, want)
		}
	}
}
