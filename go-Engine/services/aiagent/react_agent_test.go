package aiagent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

type scriptedReActModel struct {
	mu      sync.Mutex
	tools   []*schema.ToolInfo
	step    int
	handler func(step int, input []*schema.Message) (*schema.Message, error)
}

func (m *scriptedReActModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	cp := *m
	cp.tools = append([]*schema.ToolInfo(nil), tools...)
	return &cp, nil
}

func (m *scriptedReActModel) Generate(ctx context.Context, input []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.mu.Lock()
	s := m.step
	m.step++
	m.mu.Unlock()
	return m.handler(s, input)
}

func (m *scriptedReActModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func TestRunReActAgent_MastersInComputer_MultiStepAndHistory(t *testing.T) {
	var seenToolMsg bool
	var events []ToolCallEvent

	mdl := &scriptedReActModel{
		handler: func(step int, input []*schema.Message) (*schema.Message, error) {
			if step == 0 {
				return &schema.Message{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{
							ID:   "call_1",
							Type: "function",
							Function: schema.FunctionCall{
								Name:      "search_programs",
								Arguments: `{"subject_query":"computer","level":"PG","exclude_countries":["India"],"limit":10}`,
							},
						},
					},
				}, nil
			}
			for _, msg := range input {
				if msg.Role == schema.Tool && msg.ToolCallID == "call_1" {
					seenToolMsg = true
				}
			}
			return schema.AssistantMessage("Here are the matching PG Computer Science programs outside India.", nil), nil
		},
	}

	res, err := RunReActAgent(context.Background(), WorkflowRequest{
		Message:      "not in india",
		PlannerModel: mdl,
		History: []HistoryTurn{
			{Role: "user", Content: "top 10 college best for masters course in computer"},
			{Role: "assistant", Content: "Here are 5 universities in India..."},
		},
		OnEvent: func(ev ToolCallEvent) {
			events = append(events, ev)
		},
	})
	if err != nil {
		t.Fatalf("RunReActAgent failed: %v", err)
	}
	if !seenToolMsg {
		t.Fatalf("expected ReAct loop to feed tool output back to model on step 1")
	}
	if !strings.Contains(res.Answer, "outside India") {
		t.Fatalf("unexpected answer: %q", res.Answer)
	}
	if len(events) == 0 || events[0].Name != "search_programs" {
		t.Fatalf("expected search_programs tool event, got %+v", events)
	}
}

func TestRunReActAgent_GuestEvaluateStudentFit_MarksPersonalized(t *testing.T) {
	var toolPayload string
	mdl := &scriptedReActModel{
		handler: func(step int, input []*schema.Message) (*schema.Message, error) {
			if step == 0 {
				return &schema.Message{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{
							ID:   "call_fit",
							Type: "function",
							Function: schema.FunctionCall{
								Name:      "evaluate_student_fit",
								Arguments: `{"target_level":"PG","subject":"computer"}`,
							},
						},
					},
				}, nil
			}
			for _, msg := range input {
				if msg.Role == schema.Tool && msg.ToolCallID == "call_fit" {
					toolPayload = msg.Content
				}
			}
			return schema.AssistantMessage("Please sign in so I can evaluate your saved GPA and IELTS.", nil), nil
		},
	}

	res, err := RunReActAgent(context.Background(), WorkflowRequest{
		Message:      "which college fits my marks?",
		UserID:       "",
		PlannerModel: mdl,
	})
	if err != nil {
		t.Fatalf("RunReActAgent failed: %v", err)
	}
	if !res.Personalized {
		t.Fatalf("expected Personalized=true when evaluate_student_fit runs")
	}
	if !strings.Contains(toolPayload, `"auth_required":true`) {
		t.Fatalf("expected auth_required:true in tool output, got %s", toolPayload)
	}
}

func TestPlannerChatModel_SerializesToolCallsAndToolCallID(t *testing.T) {
	var captured struct {
		Messages []openAIChatMsg `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"done"}}]}`))
	}))
	defer srv.Close()

	m := &PlannerChatModel{
		BaseURL: srv.URL,
		Model:   "test-model",
		Breaker: NewCircuitBreaker(3, 60),
	}
	input := []*schema.Message{
		schema.UserMessage("top 10 CS masters"),
		{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{
				{
					ID:   "tc_1",
					Type: "function",
					Function: schema.FunctionCall{
						Name:      "search_programs",
						Arguments: `{"subject_query":"computer"}`,
					},
				},
			},
		},
		schema.ToolMessage(`{"total_matches":4}`, "tc_1"),
	}
	if _, err := m.Generate(context.Background(), input); err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if len(captured.Messages) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(captured.Messages))
	}
	if len(captured.Messages[1].ToolCalls) != 1 || captured.Messages[1].ToolCalls[0].ID != "tc_1" {
		t.Fatalf("expected assistant tool_calls to be serialized, got %+v", captured.Messages[1])
	}
	if captured.Messages[2].ToolCallID != "tc_1" {
		t.Fatalf("expected tool_call_id=tc_1, got %q", captured.Messages[2].ToolCallID)
	}
}

func TestAppendSessionTurns_100kSlidingWindow(t *testing.T) {
	var st ConversationState
	chunk := strings.Repeat("a", 10000)
	for i := 0; i < 12; i++ {
		AppendSessionTurns(&st, chunk, chunk, MaxSessionContextChars)
	}
	total := 0
	for _, turn := range st.Turns {
		total += len(turn.Content)
	}
	if total > MaxSessionContextChars {
		t.Fatalf("expected total chars <= %d, got %d", MaxSessionContextChars, total)
	}
	if len(st.Turns) != 10 {
		t.Fatalf("expected 10 turns (100k chars) after FIFO eviction, got %d", len(st.Turns))
	}
}

func TestMatchProgramTokens_CSEDoesNotMatchPoliticalScience(t *testing.T) {
	toks := tokenizeQuery("cse computer science")
	if sc := matchProgramTokens("M.Tech (Computer Science & Engineering)", toks); sc == 0 {
		t.Fatalf("expected M.Tech Computer Science & Engineering to match")
	}
	if sc := matchProgramTokens("M.A. (Political Science)", toks); sc != 0 {
		t.Fatalf("expected M.A. Political Science NOT to match computer science, got %d", sc)
	}
	if sc := matchProgramTokens("M.Sc. (Biotechnology)", toks); sc != 0 {
		t.Fatalf("expected M.Sc. Biotechnology NOT to match computer science, got %d", sc)
	}
}

func TestExtractNationalRanking_NIRFFallback(t *testing.T) {
	got := extractNationalRanking(map[string]any{
		"rankings": map[string]any{
			"national_rank": "71 (NIRF 2025, Engineering category)",
			"nirf_rank":     "71",
		},
	})
	if !strings.Contains(got, "71") || !strings.Contains(got, "NIRF") {
		t.Fatalf("expected NIRF 71 ranking, got %q", got)
	}
}
