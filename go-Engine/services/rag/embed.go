package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

var httpClient = &http.Client{Timeout: 60 * time.Second}

type embedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embedResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float64 `json:"embedding"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

const embedBatchSize = 16

// Embed turns texts into vectors using the OpenAI-compatible embeddings API.
func Embed(ctx context.Context, s Settings, texts []string) ([][]float64, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	out := make([][]float64, 0, len(texts))

	for start := 0; start < len(texts); start += embedBatchSize {
		end := start + embedBatchSize
		if end > len(texts) {
			end = len(texts)
		}
		if start%(embedBatchSize*20) == 0 {
			log.Printf(" RAG embed: %d/%d", start, len(texts))
		}
		var vectors [][]float64
		var err error
		for attempt := 0; attempt < 2; attempt++ {
			vectors, err = embedOnce(ctx, s, texts[start:end])
			if err == nil {
				break
			}
			if !retryableEmbedError(err) || attempt == 1 {
				return nil, err
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
		out = append(out, vectors...)
	}
	return out, nil
}

func retryableEmbedError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "status 429") ||
		strings.Contains(msg, "status 500") ||
		strings.Contains(msg, "status 502") ||
		strings.Contains(msg, "status 503") ||
		strings.Contains(msg, "status 504") ||
		strings.Contains(msg, "fetch failed")
}

func embedOnce(ctx context.Context, s Settings, texts []string) ([][]float64, error) {
	body, err := json.Marshal(embedRequest{Model: s.EmbedModel, Input: texts})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.EmbedBaseURL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.EmbedAPIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.EmbedAPIKey)
	}

	res, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embedding request: %w", err)
	}
	defer res.Body.Close()

	payload, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embedding status %d: %s", res.StatusCode, truncate(string(payload), 200))
	}

	var parsed embedResponse
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return nil, fmt.Errorf("embedding response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, fmt.Errorf("embedding error: %s", parsed.Error.Message)
	}
	if len(parsed.Data) != len(texts) {
		return nil, fmt.Errorf("embedding count mismatch: got %d want %d", len(parsed.Data), len(texts))
	}

	vectors := make([][]float64, len(texts))
	for _, item := range parsed.Data {
		if item.Index < 0 || item.Index >= len(texts) {
			return nil, fmt.Errorf("embedding index out of range: %d", item.Index)
		}
		if s.Dim > 0 && len(item.Embedding) != s.Dim {
			return nil, fmt.Errorf("embedding dimension %d does not match EMBED_DIM %d", len(item.Embedding), s.Dim)
		}
		vectors[item.Index] = item.Embedding
	}
	for i, v := range vectors {
		if len(v) == 0 {
			return nil, fmt.Errorf("missing embedding at index %d", i)
		}
	}
	return vectors, nil
}

// chatJSON asks the reranker model for a JSON object and returns the raw
// content. Callers validate what they get back.
func chatJSON(ctx context.Context, s Settings, system, user string, maxTokens int) (string, error) {
	payload := map[string]interface{}{
		"model": s.LLMModel,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"temperature": 0.2,
		"max_tokens":  maxTokens,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.LLMBaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.LLMAPIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.LLMAPIKey)
	}

	res, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("rerank request: %w", err)
	}
	defer res.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("rerank status %d: %s", res.StatusCode, truncate(string(raw), 200))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("rerank response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("rerank returned no choices")
	}
	return parsed.Choices[0].Message.Content, nil
}

// stripCodeFences removes ```json ... ``` wrappers small models like to add.
func stripCodeFences(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimPrefix(s, "json")
	s = strings.TrimPrefix(s, "JSON")
	if idx := strings.LastIndex(s, "```"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

// unmarshal is a tiny wrapper so other files do not import encoding/json twice.
func unmarshal(raw []byte, v interface{}) error { return json.Unmarshal(raw, v) }

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
