package ragv2

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Embedder calls Ollama /api/embeddings to produce 1024-dim float32 vectors.
type Embedder struct {
	BaseURL string
	Model   string
	Client  *http.Client
}

func NewEmbedderFromEnv() *Embedder {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("EMBED_BASE_URL")), "/")
	base = strings.TrimSuffix(base, "/v1")
	if base == "" {
		base = "http://localhost:11434"
	}
	model := strings.TrimSpace(os.Getenv("EMBED_MODEL"))
	if model == "" {
		model = DefaultEmbedModel
	}
	return &Embedder{
		BaseURL: base,
		Model:   model,
		Client:  &http.Client{Timeout: 15 * time.Second},
	}
}

// Ping checks embedder service reachability (Ollama GET /api/tags) within ctx.
func (e *Embedder) Ping(ctx context.Context) error {
	if e == nil {
		return fmt.Errorf("embedder not initialized")
	}
	base := strings.TrimRight(strings.TrimSpace(e.BaseURL), "/")
	if base == "" {
		return fmt.Errorf("embedder base url not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/tags", nil)
	if err != nil {
		return err
	}
	client := e.Client
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("embedder status %d", resp.StatusCode)
	}
	return nil
}

func (e *Embedder) modelName() string {
	if e == nil {
		return ""
	}
	return e.Model
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func (e *Embedder) Embed(ctx context.Context, text string) ([]float32, error) {
	if e == nil || e.Client == nil {
		return nil, fmt.Errorf("embedder not initialized")
	}
	text = truncateRunes(strings.TrimSpace(text), 900)
	if text == "" {
		return nil, fmt.Errorf("empty embed text")
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt*150) * time.Millisecond):
			}
		}
		body, _ := json.Marshal(map[string]string{
			"model":  e.Model,
			"prompt": text,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.BaseURL+"/api/embeddings", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := e.Client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("embed status %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("embed status %d: %s", resp.StatusCode, string(raw))
		}
		var parsed struct {
			Embedding []float32 `json:"embedding"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		if len(parsed.Embedding) == 0 {
			return nil, fmt.Errorf("empty embedding returned")
		}
		return parsed.Embedding, nil
	}
	return nil, lastErr
}
