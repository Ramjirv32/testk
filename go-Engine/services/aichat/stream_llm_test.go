package aichat

import (
	"strings"
	"testing"
)

func TestReadOpenAIStream_EmitsIncrementalSanitizedDeltas(t *testing.T) {
	stream := strings.Join([]string{
		`data: {"choices":[{"delta":{"content":"PSG College offers "}}]}`,
		`data: {"choices":[{"delta":{"content":"21 UG programmes "}}]}`,
		`data: {"choices":[{"delta":{"content":"and connects to mongodb://user:pass@host/db now."}}]}`,
		`data: [DONE]`,
	}, "\n\n")

	var chunks []string
	full, err := readOpenAIStream(strings.NewReader(stream), func(s string) {
		chunks = append(chunks, s)
	})
	if err != nil {
		t.Fatalf("readOpenAIStream error: %v", err)
	}
	if len(chunks) < 2 {
		t.Fatalf("expected multiple incremental chunks, got %d (%q)", len(chunks), chunks)
	}
	if !strings.Contains(full, "21 UG programmes") {
		t.Fatalf("unexpected full answer: %q", full)
	}
	for _, c := range chunks {
		if strings.Contains(c, "user:pass") || strings.Contains(c, "host/db") {
			t.Fatalf("secret leaked in streamed delta: %q", c)
		}
	}
}
