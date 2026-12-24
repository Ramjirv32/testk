package aiagent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWorkspaceScopeAndGuestHandoff(t *testing.T) {
	if got := WorkspaceScope("u1", "AAAA"); got != "user:u1" {
		t.Fatalf("got %q", got)
	}
	if got := WorkspaceScope("", " AAAA "); got != "guest:aaaa" {
		t.Fatalf("got %q", got)
	}
	if got := WorkspaceScope("", ""); got != "guest:anon" {
		t.Fatalf("got %q", got)
	}

	ctx := context.Background()
	guestID := "abc123abc123abc123abc123abc123ab"
	guestScope := WorkspaceScope("", guestID)
	SaveConversationState(ctx, ConversationState{
		SessionID:         "s-handoff",
		UserScope:         guestScope,
		ActiveCollegeSlug: "psg-college-of-technology",
		ActiveTopic:       "programs",
		Filters:           ConversationFilters{Level: "UG", Columns: []string{"name", "link"}},
	})

	userScope := WorkspaceScope("user-42", guestID)
	st := LoadConversationStateWithHandoff(ctx, userScope, guestID, "s-handoff")
	if st.ActiveCollegeSlug != "psg-college-of-technology" || st.ActiveTopic != "programs" || st.Filters.Level != "UG" {
		t.Fatalf("expected guest state handoff, got %+v", st)
	}
	loaded := LoadConversationState(ctx, userScope, "s-handoff")
	if loaded.ActiveCollegeSlug != "psg-college-of-technology" || loaded.Filters.Level != "UG" {
		t.Fatalf("expected state saved under user scope, got %+v", loaded)
	}
}

func TestRouteWithLLM_ForcesRouteUserQueryToolChoice(t *testing.T) {
	var captured map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{
					"message": map[string]interface{}{
						"role": "assistant",
						"tool_calls": []map[string]interface{}{
							{
								"id":   "call_route",
								"type": "function",
								"function": map[string]interface{}{
									"name":      "route_user_query",
									"arguments": `{"action":"get_college_section","college_scope":"keep_active","topic":"programs","level":"PG"}`,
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
		Breaker: NewCircuitBreaker(3, time.Minute),
	}
	plan, err := RouteWithLLM(context.Background(), cm, ConversationState{ActiveCollegeSlug: "psg-college-of-technology"}, "pg list alone", "psg-college-of-technology", "", nil)
	if err != nil {
		t.Fatalf("RouteWithLLM error: %v", err)
	}
	if plan.Action != "get_college_section" || plan.Topic != "programs" || plan.Filters.Level != "PG" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	tc, ok := captured["tool_choice"].(map[string]interface{})
	if !ok || tc["type"] != "function" {
		t.Fatalf("expected forced object tool_choice, got %#v", captured["tool_choice"])
	}
	fn, _ := tc["function"].(map[string]interface{})
	if fn["name"] != "route_user_query" {
		t.Fatalf("expected forced tool route_user_query, got %#v", tc["function"])
	}
}
