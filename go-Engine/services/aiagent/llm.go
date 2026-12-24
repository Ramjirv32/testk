package aiagent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// SimpleCircuitBreaker protects the LLM gateway from cascading 402/5xx failures.
type SimpleCircuitBreaker struct {
	mu        sync.Mutex
	failures  int
	openUntil time.Time
	threshold int
	cooldown  time.Duration
}

var DefaultLLMBreaker = NewCircuitBreaker(3, 60*time.Second)

func NewCircuitBreaker(threshold int, cooldown time.Duration) *SimpleCircuitBreaker {
	return &SimpleCircuitBreaker{threshold: threshold, cooldown: cooldown}
}

func (cb *SimpleCircuitBreaker) Allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if cb.openUntil.IsZero() {
		return true
	}
	if time.Now().After(cb.openUntil) {
		cb.openUntil = time.Time{}
		cb.failures = 0
		return true
	}
	return false
}

func (cb *SimpleCircuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.failures++
	if cb.failures >= cb.threshold {
		cb.openUntil = time.Now().Add(cb.cooldown)
	}
}

func (cb *SimpleCircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.failures = 0
	cb.openUntil = time.Time{}
}

func (cb *SimpleCircuitBreaker) State() string {
	if cb.Allow() {
		return "closed"
	}
	return "open"
}

// IsAgentV2Enabled returns true when AI_AGENT_V2=true.
func IsAgentV2Enabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("AI_AGENT_V2")), "true")
}

// IsStreamV2Enabled returns true when AI_STREAM_V2=true.
func IsStreamV2Enabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("AI_STREAM_V2")), "true")
}

// ShadowEnabled returns true when RAG_SHADOW=true. In this mode every request
// answered by the v2 workflow also runs the legacy v1 pipeline in the
// background and logs a redacted parity/latency comparison.
func ShadowEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("RAG_SHADOW")), "true")
}

// PlannerChatModel implements Eino's model.ToolCallingChatModel against an OpenAI-compatible
// /chat/completions endpoint (RAG_LLM_BASE_URL, RAG_LLM_MODEL, RAG_LLM_API_KEY),
// protected by DefaultLLMBreaker and a 6-second timeout.
type PlannerChatModel struct {
	BaseURL string
	APIKey  string
	Model   string
	Client  *http.Client
	Breaker *SimpleCircuitBreaker
	Tools   []*schema.ToolInfo
}

// NewPlannerChatModelFromEnv constructs a PlannerChatModel from environment variables.
func NewPlannerChatModelFromEnv() *PlannerChatModel {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("RAG_LLM_BASE_URL")), "/")
	key := strings.TrimSpace(os.Getenv("RAG_LLM_API_KEY"))
	mdl := strings.TrimSpace(os.Getenv("RAG_LLM_MODEL"))
	if mdl == "" {
		mdl = "gpt-4o-mini"
	}
	return &PlannerChatModel{
		BaseURL: base,
		APIKey:  key,
		Model:   mdl,
		Client:  &http.Client{Timeout: 6 * time.Second},
		Breaker: DefaultLLMBreaker,
	}
}

// WithTools returns a new PlannerChatModel instance with the given tools attached.
func (m *PlannerChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	cp := *m
	cp.Tools = append([]*schema.ToolInfo(nil), tools...)
	return &cp, nil
}

// Stream wraps Generate into a single-message Eino StreamReader.
func (m *PlannerChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

type openAIChatMsg struct {
	Role       string           `json:"role"`
	Content    string           `json:"content,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type openAIToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type openAIToolDef struct {
	Type     string `json:"type"`
	Function struct {
		Name        string      `json:"name"`
		Description string      `json:"description,omitempty"`
		Parameters  interface{} `json:"parameters,omitempty"`
	} `json:"function"`
}

// Generate calls /chat/completions with bound tools and returns an Eino *schema.Message.
func (m *PlannerChatModel) Generate(ctx context.Context, input []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(m.BaseURL) == "" {
		return nil, fmt.Errorf("RAG_LLM_BASE_URL not configured")
	}
	breaker := m.Breaker
	if breaker == nil {
		breaker = DefaultLLMBreaker
	}
	if !breaker.Allow() {
		return nil, fmt.Errorf("llm circuit breaker open")
	}

	msgs := make([]openAIChatMsg, 0, len(input))
	for _, in := range input {
		if in == nil {
			continue
		}
		msgs = append(msgs, openAIChatMsg{
			Role:    string(in.Role),
			Content: in.Content,
		})
	}

	payload := map[string]interface{}{
		"model":       m.Model,
		"messages":    msgs,
		"temperature": 0,
	}
	if len(m.Tools) > 0 {
		tools := make([]openAIToolDef, 0, len(m.Tools))
		for _, t := range m.Tools {
			if t == nil {
				continue
			}
			var def openAIToolDef
			def.Type = "function"
			def.Function.Name = t.Name
			def.Function.Description = t.Desc
			if t.ParamsOneOf != nil {
				if js, err := t.ParamsOneOf.ToJSONSchema(); err == nil && js != nil {
					def.Function.Parameters = js
				}
			}
			if def.Function.Parameters == nil {
				def.Function.Parameters = map[string]interface{}{"type": "object", "properties": map[string]interface{}{}}
			}
			tools = append(tools, def)
		}
		payload["tools"] = tools
		payload["tool_choice"] = "auto"
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	callCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	endpoint := strings.TrimRight(m.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if m.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+m.APIKey)
	}

	client := m.Client
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		breaker.RecordFailure()
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		breaker.RecordFailure()
		return nil, err
	}
	if resp.StatusCode == http.StatusPaymentRequired || resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		breaker.RecordFailure()
		return nil, fmt.Errorf("llm gateway status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("llm gateway status %d", resp.StatusCode)
	}

	var parsed struct {
		Choices []struct {
			Message openAIChatMsg `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		breaker.RecordFailure()
		return nil, err
	}
	if len(parsed.Choices) == 0 {
		breaker.RecordFailure()
		return nil, fmt.Errorf("llm returned empty choices")
	}

	breaker.RecordSuccess()
	choice := parsed.Choices[0].Message
	out := &schema.Message{
		Role:    schema.Assistant,
		Content: choice.Content,
	}
	for _, tc := range choice.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, schema.ToolCall{
			ID:   tc.ID,
			Type: tc.Type,
			Function: schema.FunctionCall{
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			},
		})
	}
	return out, nil
}

// LLMPlan holds the structured tool selection and parameters planned by the LLM.
type LLMPlan struct {
	ToolName      string `json:"tool_name"`
	Intent        Intent `json:"intent"`
	SemanticQuery string `json:"semantic_query,omitempty"`
}

// PlannerToolInfos returns the Eino ToolInfo definitions for the agentic RAG planner.
func PlannerToolInfos() []*schema.ToolInfo {
	return []*schema.ToolInfo{
		{
			Name: "list_colleges",
			Desc: "Find colleges and universities by country and/or city, with an optional limit (e.g. 'list of colleges in India just 5').",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"country": {Type: schema.String, Desc: "Normalized country name (e.g. India, United Kingdom, Canada)"},
				"city":    {Type: schema.String, Desc: "City name (e.g. London, Chennai)"},
				"limit":   {Type: schema.Integer, Desc: "Number of colleges to return (default 10, max 50)"},
			}),
		},
		{
			Name: "query_qs_rankings",
			Desc: "Query QS World University Rankings by edition year, country, city, region, or global top-N.",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"year":            {Type: schema.Integer, Desc: "QS edition year (e.g. 2026)"},
				"country":         {Type: schema.String, Desc: "Country name"},
				"city":            {Type: schema.String, Desc: "City name"},
				"region":          {Type: schema.String, Desc: "Region name (e.g. Europe, Asia)"},
				"limit":           {Type: schema.Integer, Desc: "Max universities to return"},
				"global_filtered": {Type: schema.Boolean, Desc: "True when asking for global top N filtered by country/city"},
			}),
		},
		{
			Name: "search_colleges_semantic",
			Desc: "Search detailed university information for fuzzy or discovery questions (e.g. eligibility criteria, IELTS 6.5, scholarships, comparisons).",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"query":   {Type: schema.String, Desc: "Semantic search query", Required: true},
				"country": {Type: schema.String, Desc: "Optional country filter"},
				"section": {Type: schema.String, Desc: "Optional section: overview, fees, placements, rankings, admissions, scholarships, programs"},
				"limit":   {Type: schema.Integer, Desc: "Number of hits to retrieve (default 5)"},
			}),
		},
		{
			Name: "get_college_section",
			Desc: "Get a specific section (fees, placements, admissions, programs, rankings, overview) for a named college or active college slug.",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"college_query": {Type: schema.String, Desc: "College name or acronym mentioned"},
				"section":       {Type: schema.String, Desc: "Section name"},
			}),
		},
		{
			Name: "evaluate_eligibility",
			Desc: "Fetch the authenticated student's profile (IELTS/GRE/GPA) and evaluate eligibility against candidate universities.",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"country": {Type: schema.String, Desc: "Preferred country"},
				"city":    {Type: schema.String, Desc: "Preferred city"},
				"year":    {Type: schema.Integer, Desc: "QS edition year"},
			}),
		},
		{
			Name: "count_colleges",
			Desc: "Count how many colleges and universities are available.",
		},
	}
}

// PlanWithLLM invokes the Eino ToolCallingChatModel to choose the right tool and structured parameters.
func PlanWithLLM(ctx context.Context, cm model.ToolCallingChatModel, msg, collegeSlug, explicitTopic string, prevUserPrompts []string) (LLMPlan, error) {
	if cm == nil {
		cm = NewPlannerChatModelFromEnv()
	}
	bound, err := cm.WithTools(PlannerToolInfos())
	if err != nil {
		return LLMPlan{}, err
	}
	sysPrompt := "You are the TRU AI query planner. Select the single best tool for the user's request and extract structured parameters. " +
		"Handle typos, slang, and natural phrasing. Never leak a previous college context into country lists, QS rankings, counts, or personal recommendations. " +
		"Previous user prompts are context only: they may clarify references (same college, same table, same limit) but the current Query always wins."
	userPrompt := fmt.Sprintf("Query: %s\nPreviousCollegeSlug: %s\nExplicitTopic: %s", strings.TrimSpace(msg), strings.TrimSpace(collegeSlug), strings.TrimSpace(explicitTopic))
	if len(prevUserPrompts) > 0 {
		if len(prevUserPrompts) > 4 {
			prevUserPrompts = prevUserPrompts[len(prevUserPrompts)-4:]
		}
		lines := make([]string, 0, len(prevUserPrompts))
		for _, p := range prevUserPrompts {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if r := []rune(p); len(r) > 300 {
				p = string(r[:300])
			}
			lines = append(lines, "- "+p)
		}
		if len(lines) > 0 {
			userPrompt += "\nPreviousUserPrompts:\n" + strings.Join(lines, "\n")
		}
	}

	resp, err := bound.Generate(ctx, []*schema.Message{
		schema.SystemMessage(sysPrompt),
		schema.UserMessage(userPrompt),
	})
	if err != nil {
		return LLMPlan{}, err
	}
	if resp == nil || len(resp.ToolCalls) == 0 {
		return LLMPlan{}, fmt.Errorf("llm did not select a tool")
	}

	tc := resp.ToolCalls[0]
	var args struct {
		Country        string `json:"country"`
		City           string `json:"city"`
		Region         string `json:"region"`
		Year           int    `json:"year"`
		Limit          int    `json:"limit"`
		GlobalFiltered bool   `json:"global_filtered"`
		Query          string `json:"query"`
		Section        string `json:"section"`
		CollegeQuery   string `json:"college_query"`
	}
	if strings.TrimSpace(tc.Function.Arguments) != "" {
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
			return LLMPlan{}, err
		}
	}

	in := Intent{
		RawQuery:         strings.TrimSpace(msg),
		Country:          strings.TrimSpace(args.Country),
		City:             strings.TrimSpace(args.City),
		Region:           strings.TrimSpace(args.Region),
		Year:             args.Year,
		Limit:            args.Limit,
		IsGlobalFiltered: args.GlobalFiltered,
		CollegeQuery:     strings.TrimSpace(args.CollegeQuery),
		CollegeSlug:      strings.TrimSpace(collegeSlug),
	}

	switch tc.Function.Name {
	case "list_colleges":
		in.Topic = "college_list"
		in.CollegeSlug = ""
	case "query_qs_rankings":
		in.Topic = "qs_top"
		in.CollegeSlug = ""
	case "count_colleges":
		in.Topic = "count"
		in.CollegeSlug = ""
	case "evaluate_eligibility", "get_student_profile":
		in.Topic = "recommendation"
		in.NeedsAuth = true
		in.CollegeSlug = ""
	case "search_colleges_semantic":
		in.Topic = args.Section
		if in.Topic == "" {
			in.Topic = "overview"
		}
		in.CollegeSlug = ""
	case "get_college_section":
		in.Topic = args.Section
		if in.Topic == "" {
			in.Topic = strings.TrimSpace(explicitTopic)
		}
		if in.Topic == "" {
			in.Topic = "overview"
		}
		if in.CollegeQuery != "" && !slugMatchesQuery(in.CollegeSlug, in.CollegeQuery) {
			in.CollegeSlug = ""
		}
	default:
		return LLMPlan{}, fmt.Errorf("unknown tool %q", tc.Function.Name)
	}

	return LLMPlan{
		ToolName:      tc.Function.Name,
		Intent:        in,
		SemanticQuery: strings.TrimSpace(args.Query),
	}, nil
}
