package aiagent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRunWorkflow_OffTopicDoesNotFallbackLegacy(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{
					"message": map[string]interface{}{
						"role":    "assistant",
						"content": "I'm TRU AI — I can only help with university and college questions.",
					},
				},
			},
		})
	}))
	defer srv.Close()

	cm := &PlannerChatModel{
		BaseURL: srv.URL,
		Model:   "test-model",
		Client:  srv.Client(),
		Breaker: NewCircuitBreaker(5, time.Minute),
	}

	res, err := RunWorkflow(ctx, WorkflowRequest{
		SessionID:    "s-off-topic-1",
		UserScope:    WorkspaceScope("", "gid-off-topic"),
		GuestID:      "gid-off-topic",
		Message:      "tell me a joke about cats",
		Slug:         "psg-college-of-technology",
		PlannerModel: cm,
	})
	if err != nil {
		t.Fatalf("RunWorkflow error: %v", err)
	}
	if res.FallbackLegacy {
		t.Fatalf("expected direct ReAct response without legacy fallback, got %+v", res)
	}
	if res.Answer == "" {
		t.Fatal("expected direct off-topic refusal answer")
	}
}

func TestRunWorkflow_RouterFailureEmitsErrorEvent(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "gateway down", http.StatusInternalServerError)
	}))
	defer srv.Close()

	cm := &PlannerChatModel{
		BaseURL: srv.URL,
		Model:   "test-model",
		Client:  srv.Client(),
		Breaker: NewCircuitBreaker(5, time.Minute),
	}
	var events []ToolCallEvent
	res, err := RunWorkflow(ctx, WorkflowRequest{
		SessionID:    "s-router-err-1",
		UserScope:    "guest:gid-router-err",
		Message:      "what is the meaning of life",
		PlannerModel: cm,
		OnEvent: func(ev ToolCallEvent) {
			events = append(events, ev)
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.SkipCache {
		t.Fatalf("expected SkipCache=true on LLM failure")
	}
	found := false
	for _, ev := range events {
		if ev.Name == "react_agent" && ev.Status == "error" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected react_agent error event, got %+v", events)
	}
}
