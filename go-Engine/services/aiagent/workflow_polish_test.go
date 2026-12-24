package aiagent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRunWorkflow_OffTopicClearsActiveCollege(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{
					"message": map[string]interface{}{
						"role": "assistant",
						"tool_calls": []map[string]interface{}{
							{
								"id":   "call_off",
								"type": "function",
								"function": map[string]interface{}{
									"name":      "route_user_query",
									"arguments": `{"action":"off_topic","college_scope":"clear_active"}`,
								},
							},
						},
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
	sid := "s-off-topic-1"
	scope := WorkspaceScope("", "gid-off-topic")
	SaveConversationState(ctx, ConversationState{
		SessionID:         sid,
		UserScope:         scope,
		ActiveCollegeSlug: "psg-college-of-technology",
		ActiveTopic:       "programs",
		Filters:           ConversationFilters{Level: "UG"},
	})

	res, err := RunWorkflow(ctx, WorkflowRequest{
		SessionID:    sid,
		UserScope:    scope,
		GuestID:      "gid-off-topic",
		Message:      "tell me a joke about cats",
		Slug:         "psg-college-of-technology",
		PlannerModel: cm,
	})
	if err != nil {
		t.Fatalf("RunWorkflow error: %v", err)
	}
	if !res.ClearActiveCollege || res.FallbackLegacy {
		t.Fatalf("expected clear_active direct off-topic result, got %+v", res)
	}
	if res.Answer == "" {
		t.Fatal("expected direct off-topic refusal answer")
	}
	st := LoadConversationState(ctx, scope, sid)
	if st.ActiveCollegeSlug != "" || st.ActiveTopic != "" {
		t.Fatalf("expected cleared conversation state, got %+v", st)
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
	_, _ = RunWorkflow(ctx, WorkflowRequest{
		SessionID:    "s-router-err-1",
		UserScope:    "guest:gid-router-err",
		Message:      "what is the meaning of life",
		PlannerModel: cm,
		OnEvent: func(ev ToolCallEvent) {
			events = append(events, ev)
		},
	})
	found := false
	for _, ev := range events {
		if ev.Name == "route_user_query" && ev.Status == "error" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected route_user_query error event, got %+v", events)
	}
}
