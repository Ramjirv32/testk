package aiagent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gobackend/services/aiobs"
	"gobackend/services/ragv2"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
)

const reactSystemPrompt = `You are TRU AI, an accurate university and course advisor.
You have 6 read-only tools to query the live university catalog (up to 12 structured sections per college: overview, rankings, ug_programs, pg_programs, phd_programs, admissions, departments, fees, placements, scholarships, campus, student_statistics), QS World University Rankings, the Qdrant knowledge base, and signed-in student profiles.

STRICT RULES:
1. NEVER guess or invent universities, programs, fees, placements, rankings, or URLs. Every factual claim must come from tool outputs in this conversation.
2. ALWAYS respect all user constraints across turns (degree level UG/PG/PhD, subject keywords, included/excluded countries such as exclude_countries=["India"], cities, budget, or limit).
3. RANKING FALLBACK RULE (CRITICAL):
   - Never stop at QS World Ranking alone! Many universities (especially in India, e.g., NIRF, or domestic rankings in other countries) are NOT in QS World Rankings but DO have verified national/department rankings inside their "rankings" section (national_rank, nirf_rank, department_rankings, qs_asia_rank, state_rank).
   - Whenever QS rank is missing/unavailable, ALWAYS check "national_rank" or call get_college_details(sections=["rankings"]) — and if comparing multiple previously listed colleges ("best ranking out of these 10"), use get_college_details in BATCH mode (names=[...] or slugs=[...], sections=["rankings"]) in a SINGLE tool call!
4. INSPECT tool outputs before answering:
   - If search_programs or search_colleges returns fewer matches than requested or 0 matches, check broader keywords or query_qs_rankings, and clearly state the exact count found in the detailed catalog.
   - If a user asks for top global universities (e.g. CS Masters outside India) and the detailed course catalog has only a few matches, return those exact matched universities AND call query_qs_rankings to note global QS leaders not yet in the detailed course catalog.
5. For open-ended or descriptive questions (campus life, eligibility details, comparisons), use semantic_search_rag or get_college_details.
6. For personalized fit ("which college fits my marks?", "am I eligible?"), ALWAYS call evaluate_student_fit. If auth_required or missing_fields is returned, politely ask the user to sign in or share their GPA/IELTS/GRE.
7. Never expose internal database field names, collection names, or unapproved records. Keep answers clear, concise, and well-structured.`

// RunReActAgent executes a bounded multi-step Eino ReAct tool-calling loop
// over the 6 composable domain tools and returns a grounded WorkflowResult.
func RunReActAgent(ctx context.Context, req WorkflowRequest) (WorkflowResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return WorkflowResult{}, err
	}

	mdl := req.PlannerModel
	if mdl == nil {
		mdl = NewPlannerChatModelFromEnv()
	}

	state := newReactTurnState(req)
	tools, err := buildReActTools(state)
	if err != nil {
		return WorkflowResult{}, fmt.Errorf("build react tools: %w", err)
	}

	agent, err := react.NewAgent(ctx, &react.AgentConfig{
		ToolCallingModel: mdl,
		ToolsConfig: compose.ToolsNodeConfig{
			Tools: tools,
		},
		MaxStep: 12,
	})
	if err != nil {
		return WorkflowResult{}, fmt.Errorf("create react agent: %w", err)
	}

	msgs := buildReActMessages(req, state.activeSlug)
	tAgent := time.Now()
	outMsg, err := agent.Generate(ctx, msgs)
	if err != nil {
		aiobs.RecordLLMCall(true)
		emitTool(req, "tc-react", "react_agent", "Reasoning over your question", "error", tAgent, err)
		if ctx.Err() != nil {
			return WorkflowResult{}, ctx.Err()
		}
		return WorkflowResult{
			Route:     RouteAgenticWorkflow,
			Topic:     "general",
			SkipCache: true,
			Answer:    "I couldn't complete that request right now because the AI reasoning service is temporarily unavailable. Please try again in a moment.",
		}, nil
	}
	aiobs.RecordLLMCall(false)

	answer := strings.TrimSpace(outMsg.Content)
	if answer == "" {
		answer = "I couldn't find enough verified information to answer that. Try rephrasing your question or specifying a university or country."
	}

	topic := state.lastTopic
	if topic == "" {
		topic = "general"
	}

	state.mu.Lock()
	blocks := append([]WorkflowBlock(nil), state.blocks...)
	slug := state.activeSlug
	name := state.activeName
	personalized := state.personalized
	ragHits := append([]ragv2.SearchHit(nil), state.ragHits...)
	shownColleges := append([]ShownCollegeRef(nil), state.shownColleges...)
	state.mu.Unlock()

	return WorkflowResult{
		Route:                RouteAgenticWorkflow,
		Topic:                topic,
		Answer:               answer,
		Blocks:               blocks,
		ResolvedSlug:         slug,
		ResolvedCollegeQuery: name,
		Personalized:         personalized,
		RAGHits:              ragHits,
		ShownColleges:        shownColleges,
	}, nil
}

func buildReActMessages(req WorkflowRequest, activeSlug string) []*schema.Message {
	sys := reactSystemPrompt
	if strings.TrimSpace(activeSlug) != "" {
		sys += fmt.Sprintf("\n\nActive college context from UI/session: slug=%q (use only if the user's prompt refers to the current/previous college; ignore if they ask a global question or switch colleges).", strings.TrimSpace(activeSlug))
	}
	if len(req.LastShownColleges) > 0 {
		var refs []string
		for _, c := range req.LastShownColleges {
			r := c.Name
			if c.Slug != "" {
				r += " (slug=" + c.Slug + ")"
			}
			if disp := formatDisplayRank(c.QSRank, c.NationalRank); disp != "-" {
				r += " [" + disp + "]"
			}
			refs = append(refs, r)
		}
		sys += "\n\nColleges shown in the previous turn of this session (use batch get_college_details with slugs[]/names[] when the user refers to \"these\", \"this 10\", or asks for rankings/details across them):\n- " + strings.Join(refs, "\n- ")
	}
	if strings.TrimSpace(req.UserID) == "" {
		sys += "\nCurrent user status: guest (not signed in)."
	} else {
		sys += "\nCurrent user status: signed in."
	}

	msgs := []*schema.Message{
		schema.SystemMessage(sys),
	}

	// Include recent conversation history (up to last 12 turns from rolling 100k session memory).
	hist := req.History
	if len(hist) > 12 {
		hist = hist[len(hist)-12:]
	}
	for _, h := range hist {
		c := strings.TrimSpace(h.Content)
		if c == "" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(h.Role), "assistant") || strings.EqualFold(strings.TrimSpace(h.Role), "ai") {
			msgs = append(msgs, schema.AssistantMessage(c, nil))
		} else {
			msgs = append(msgs, schema.UserMessage(c))
		}
	}

	// Fallback if caller only populated PreviousUserPrompts
	if len(hist) == 0 && len(req.PreviousUserPrompts) > 0 {
		for _, p := range req.PreviousUserPrompts {
			if t := strings.TrimSpace(p); t != "" {
				msgs = append(msgs, schema.UserMessage(t))
			}
		}
	}

	msgs = append(msgs, schema.UserMessage(strings.TrimSpace(req.Message)))
	return msgs
}

// CompileGraph helper check for interface compatibility with PlannerChatModel.
var _ model.ToolCallingChatModel = (*PlannerChatModel)(nil)
