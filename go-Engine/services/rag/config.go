// Package rag implements semantic college retrieval on top of Qdrant.
//
// The pipeline is deliberately layered so a failure never produces a wrong
// answer:
//
//	Mongo (hard filters: country, discipline)  ->  candidate ids
//	Qdrant (vector search restricted to those ids)
//	LLM (re-orders the candidates and writes a one-line reason)
//
// The LLM only ever sees candidates that already passed the database filters,
// and any id it invents is dropped, so the worst case is "less well ordered",
// never "a college that does not exist" or "a college outside the request".
package rag

import (
	"os"
	"strconv"
	"strings"
)

// Settings is the resolved configuration for the pipeline.
type Settings struct {
	QdrantURL     string
	QdrantAPIKey  string
	Collection    string
	EmbedBaseURL  string
	EmbedModel    string
	EmbedAPIKey   string
	Dim           int
	LLMModel      string
	LLMBaseURL    string
	LLMAPIKey     string
	SyncIntervalS int
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// LoadSettings reads the environment with sensible local defaults.
func LoadSettings() Settings {
	base := env("EMBED_BASE_URL", "http://localhost:20128/v1")
	dim, err := strconv.Atoi(env("EMBED_DIM", "1024"))
	if err != nil || dim <= 0 {
		dim = 1024
	}
	interval, err := strconv.Atoi(env("RAG_SYNC_INTERVAL_SECONDS", "300"))
	if err != nil || interval < 30 {
		interval = 300
	}
	key := os.Getenv("EMBED_API_KEY")
	if key == "" {
		key = os.Getenv("OPENAI_API_KEY")
	}
	return Settings{
		QdrantURL:    strings.TrimRight(env("QDRANT_URL", "http://localhost:6333"), "/"),
		QdrantAPIKey: os.Getenv("QDRANT_API_KEY"),
		Collection:   env("QDRANT_COLLECTION", "colleges_v1"),
		EmbedBaseURL: strings.TrimRight(base, "/"),
		EmbedModel:   env("EMBED_MODEL", "mistral/mistral-embed"),
		EmbedAPIKey:  key,
		Dim:          dim,
		// The reranker speaks the same OpenAI-compatible API as the embedder.
		LLMModel:      env("RAG_LLM_MODEL", env("OMNIROUTE_MODEL", "codex/gpt-5.6-sol")),
		LLMBaseURL:    strings.TrimRight(env("RAG_LLM_BASE_URL", base), "/"),
		LLMAPIKey:     env("RAG_LLM_API_KEY", key),
		SyncIntervalS: interval,
	}
}

// Enabled reports whether the pipeline has enough configuration to run.
func (s Settings) Enabled() bool {
	return s.QdrantURL != "" && s.EmbedModel != "" && s.EmbedBaseURL != "" && s.Dim > 0
}
