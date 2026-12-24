package college

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"gobackend/config"
	"gobackend/services/aiagent"
	"gobackend/services/aiobs"
	"gobackend/services/messaging"
	"gobackend/services/ragv2"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// aiHealthSection is the non-blocking, timeout-bounded AI readiness payload.
type aiHealthSection struct {
	Status           string                 `json:"status"` // ok | degraded
	Mongo            string                 `json:"mongo"`
	Qdrant           string                 `json:"qdrant"`
	QdrantAlias      string                 `json:"qdrant_alias,omitempty"`
	QdrantCollection string                 `json:"qdrant_collection,omitempty"`
	Embedder         string                 `json:"embedder"`
	LLMBreaker       string                 `json:"llm_breaker"`
	Metrics          map[string]interface{} `json:"metrics"`
}

// collectAIHealth runs MongoDB ping, Qdrant alias health and embedder
// reachability concurrently under a 1.5s budget. A hung dependency is reported
// as "timeout" and never blocks the health response.
func collectAIHealth(parent context.Context) aiHealthSection {
	out := aiHealthSection{
		LLMBreaker: aiagent.DefaultLLMBreaker.State(),
		Metrics:    aiobs.MetricsSnapshot(),
	}
	ctx, cancel := context.WithTimeout(parent, 2500*time.Millisecond)
	defer cancel()

	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(3)

	// 1. MongoDB ping (SecondaryPreferred is fine for readiness).
	go func() {
		defer wg.Done()
		state := "ok"
		if config.TruDB == nil && config.Client == nil {
			state = "not configured"
		} else if config.TruDB != nil {
			if err := config.TruDB.Client().Ping(ctx, readpref.SecondaryPreferred()); err != nil {
				state = "unreachable"
			}
		} else if err := config.Client.Ping(ctx, nil); err != nil {
			state = "unreachable"
		}
		mu.Lock()
		out.Mongo = state
		mu.Unlock()
	}()

	// 2. Qdrant alias -> collection health.
	go func() {
		defer wg.Done()
		alias, target, ok := ragv2.AliasHealth(ctx)
		mu.Lock()
		out.QdrantAlias = alias
		out.QdrantCollection = target
		if ok {
			out.Qdrant = "ok"
		} else {
			out.Qdrant = "unavailable"
		}
		mu.Unlock()
	}()

	// 3. Ollama embedder reachability.
	go func() {
		defer wg.Done()
		state := "ok"
		if err := ragv2.NewEmbedderFromEnv().Ping(ctx); err != nil {
			state = "unreachable"
		}
		mu.Lock()
		out.Embedder = state
		mu.Unlock()
	}()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}

	mu.Lock()
	if out.Mongo == "" {
		out.Mongo = "timeout"
	}
	if out.Qdrant == "" {
		out.Qdrant = "timeout"
	}
	if out.Embedder == "" {
		out.Embedder = "timeout"
	}
	section := out
	mu.Unlock()

	if section.Mongo == "ok" && section.Qdrant == "ok" && section.Embedder == "ok" && section.LLMBreaker != "open" {
		section.Status = "ok"
	} else {
		section.Status = "degraded"
	}
	return section
}

// HealthCheck reports the real state of the dependencies a deploy needs.
func HealthCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	status := "healthy"
	code := http.StatusOK
	checks := map[string]string{}

	if config.Client == nil {
		status = "degraded"
		code = http.StatusServiceUnavailable
		checks["mongo"] = "not configured"
	} else if err := config.Client.Ping(ctx, nil); err != nil {
		status = "degraded"
		code = http.StatusServiceUnavailable
		checks["mongo"] = "unreachable"
	} else {
		checks["mongo"] = "ok"
	}

	if config.RedisClient != nil {
		if err := config.RedisClient.Ping(ctx).Err(); err != nil {
			checks["redis"] = "unreachable"
			// Redis is a cache; the API still works without it.
		} else {
			checks["redis"] = "ok"
		}
	} else {
		checks["redis"] = "not configured"
	}

	// These are optional dependencies: report their state without failing the
	// process check (the API still serves reads if the broker or mail is down).
	if strings.TrimSpace(os.Getenv("RABBITMQ_URL")) == "" && !messaging.RabbitMQConnected() {
		checks["rabbitmq"] = "not configured"
	} else if messaging.RabbitMQConnected() {
		checks["rabbitmq"] = "ok"
	} else {
		checks["rabbitmq"] = "unreachable"
	}
	if strings.TrimSpace(os.Getenv("SMTP_HOST")) != "" &&
		strings.TrimSpace(os.Getenv("SMTP_EMAIL")) != "" &&
		strings.TrimSpace(os.Getenv("SMTP_PASSWORD")) != "" {
		checks["smtp"] = "configured"
	} else {
		checks["smtp"] = "not configured"
	}

	// AI readiness is informational and never flips the core health status.
	ai := collectAIHealth(r.Context())

	_ = bson.M{}
	utils.RespondJSON(w, code, map[string]interface{}{
		"status":  status,
		"backend": "Go",
		"version": "1.1.0",
		"checks":  checks,
		"ai":      ai,
		"time":    time.Now().UTC(),
	})
}
