package aiagent

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"gobackend/config"
	"gobackend/services/qshistory"
	"gobackend/services/ragv2"

	"github.com/cloudwego/eino/components/tool"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
	"golang.org/x/sync/errgroup"
)

// ToolCallEvent records tool execution telemetry for SSE progress & observability.
type ToolCallEvent struct {
	CallID   string `json:"tool_call_id"`
	Name     string `json:"tool_name"`
	Label    string `json:"label"`
	Status   string `json:"status"` // start, end, error
	Duration int64  `json:"duration_ms,omitempty"`
	Error    string `json:"error,omitempty"`
}

// ToolRegistry holds typed read-only domain tools for the Eino workflow.
type ToolRegistry struct {
	Tools []tool.BaseTool
}

// StudentAcademicProfile holds minimal authenticated student scores for eligibility checks.
type StudentAcademicProfile struct {
	UserID            string  `json:"user_id"`
	FullName          string  `json:"full_name,omitempty"`
	IELTSOverall      float64 `json:"ielts_overall,omitempty"`
	IELTSMinBand      float64 `json:"ielts_min_band,omitempty"`
	GRETotal          int     `json:"gre_total,omitempty"`
	GREQuant          int     `json:"gre_quant,omitempty"`
	GREVerbal         int     `json:"gre_verbal,omitempty"`
	GPA               float64 `json:"gpa,omitempty"`
	GPAScale          float64 `json:"gpa_scale,omitempty"`
	PreferredCountry  string  `json:"preferred_country,omitempty"`
	ProfileIncomplete bool    `json:"profile_incomplete"`
}

// EligibilityRow summarizes deterministic admission eligibility for a university.
type EligibilityRow struct {
	University string `json:"university"`
	Country    string `json:"country"`
	QSRank     string `json:"qs_rank"`
	Status     string `json:"status"` // Eligible | Borderline | Below Requirement | Unknown — verify official admissions page
	Note       string `json:"note"`
}

// RunParallel executes bounded concurrent tool functions with context cancellation.
func RunParallel(ctx context.Context, fns ...func(context.Context) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for _, fn := range fns {
		if fn == nil {
			continue
		}
		f := fn
		g.Go(func() error {
			if err := gctx.Err(); err != nil {
				return err
			}
			return f(gctx)
		})
	}
	return g.Wait()
}

// FetchStudentProfile reads minimal academic fields for an authenticated user using PrimaryPreferred.
// Never accepts a client-supplied or model-supplied userID.
func FetchStudentProfile(ctx context.Context, authUserID string) (StudentAcademicProfile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return StudentAcademicProfile{}, err
	}
	uid := strings.TrimSpace(authUserID)
	if uid == "" {
		return StudentAcademicProfile{}, fmt.Errorf("unauthorized: authentication required")
	}
	if config.TruDB == nil {
		return StudentAcademicProfile{}, fmt.Errorf("database not initialized")
	}
	col := config.TruDB.Collection("student_profiles", options.Collection().SetReadPreference(readpref.PrimaryPreferred()))
	proj := bson.M{
		"user_id":   1,
		"full_name": 1,
		"country":   1,
		"academic":  1,
	}
	var doc bson.M
	err := col.FindOne(ctx, bson.M{"user_id": uid}, options.FindOne().SetProjection(proj)).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return StudentAcademicProfile{UserID: uid, ProfileIncomplete: true}, nil
		}
		if ctx.Err() != nil {
			return StudentAcademicProfile{}, ctx.Err()
		}
		return StudentAcademicProfile{UserID: uid, ProfileIncomplete: true}, nil
	}

	return parseStudentProfileDoc(uid, doc), nil
}

func parseStudentProfileDoc(uid string, doc bson.M) StudentAcademicProfile {
	prof := StudentAcademicProfile{UserID: uid}
	if s, ok := doc["full_name"].(string); ok {
		prof.FullName = strings.TrimSpace(s)
	}
	if s, ok := doc["country"].(string); ok {
		prof.PreferredCountry = strings.TrimSpace(s)
	}
	if acad := toBSONMap(doc["academic"]); acad != nil {
		prof.IELTSOverall = toFloat(acad["ielts_overall"])
		if prof.IELTSOverall == 0 {
			prof.IELTSOverall = toFloat(acad["ielts"])
		}
		prof.IELTSMinBand = toFloat(acad["ielts_min_band"])
		if prof.IELTSMinBand == 0 {
			prof.IELTSMinBand = toFloat(acad["ielts_band"])
		}
		prof.GRETotal = int(toFloat(acad["gre_total"]))
		if prof.GRETotal == 0 {
			prof.GRETotal = int(toFloat(acad["gre"]))
		}
		prof.GREQuant = int(toFloat(acad["gre_quant"]))
		if prof.GREQuant == 0 {
			prof.GREQuant = int(toFloat(acad["gre_quantitative"]))
		}
		prof.GREVerbal = int(toFloat(acad["gre_verbal"]))
		prof.GPA = toFloat(acad["gpa"])
		if prof.GPA == 0 {
			prof.GPA = toFloat(acad["gpa_score"])
		}
		prof.GPAScale = toFloat(acad["gpa_scale"])
	}
	prof.ProfileIncomplete = prof.IELTSOverall == 0 && prof.IELTSMinBand == 0 &&
		prof.GRETotal == 0 && prof.GREQuant == 0 && prof.GREVerbal == 0 && prof.GPA == 0
	return prof
}

func toBSONMap(v interface{}) map[string]interface{} {
	switch m := v.(type) {
	case nil:
		return nil
	case bson.M:
		return map[string]interface{}(m)
	case map[string]interface{}:
		return m
	case primitive.D:
		out := make(map[string]interface{}, len(m))
		for _, elem := range m {
			out[elem.Key] = elem.Value
		}
		return out
	default:
		return nil
	}
}

// EvaluateEligibility compares student scores against candidate universities
// deterministically without catalog cutoffs (all candidates -> Unknown). Use
// EvaluateEligibilityWithCutoffs after FetchCutoffsForCandidates for verified
// comparisons. It never treats QS rank as admission eligibility and marks
// unknown requirements explicitly.
func EvaluateEligibility(prof StudentAcademicProfile, candidates []qshistory.RankingEditionRecord) []EligibilityRow {
	return EvaluateEligibilityWithCutoffs(prof, candidates, nil)
}

var (
	qdrantPoolOnce sync.Once
	qdrantPoolRepo *ragv2.QdrantRepo
	qdrantPoolErr  error
	embedPoolOnce  sync.Once
	embedPoolCli   *ragv2.Embedder
)

func getPooledQdrantRepo() (*ragv2.QdrantRepo, error) {
	qdrantPoolOnce.Do(func() {
		qdrantPoolRepo, qdrantPoolErr = ragv2.NewQdrantRepo("")
	})
	return qdrantPoolRepo, qdrantPoolErr
}

func getPooledEmbedder() *ragv2.Embedder {
	embedPoolOnce.Do(func() {
		embedPoolCli = ragv2.NewEmbedderFromEnv()
	})
	return embedPoolCli
}

// SearchQdrantApproved searches Qdrant v2 via the pooled client & alias enforcing approval_status=approved.
func SearchQdrantApproved(ctx context.Context, query, country, section string, limit uint64) ([]ragv2.SearchHit, error) {
	return SearchQdrantApprovedScoped(ctx, query, "", "", country, section, limit)
}

// SearchQdrantApprovedScoped searches the Qdrant alias with optional college_id/slug metadata filters.
func SearchQdrantApprovedScoped(ctx context.Context, query, collegeID, slug, country, section string, limit uint64) ([]ragv2.SearchHit, error) {
	return SearchQdrantApprovedWithOpts(ctx, ragv2.SearchFilterOpts{
		CollegeID: collegeID,
		Slug:      slug,
		Country:   country,
		Section:   section,
		QueryText: query,
		Limit:     limit,
	})
}

// SearchQdrantApprovedWithOpts searches the Qdrant alias using full SearchFilterOpts (including ExcludeCountries).
func SearchQdrantApprovedWithOpts(ctx context.Context, opts ragv2.SearchFilterOpts) ([]ragv2.SearchHit, error) {
	q, err := getPooledQdrantRepo()
	if err != nil {
		return nil, err
	}
	emb := getPooledEmbedder()
	vec, err := emb.Embed(ctx, opts.QueryText)
	if err != nil {
		return nil, err
	}
	return q.SearchApprovedWithFilter(ctx, ragv2.AliasName(), vec, opts)
}

func toFloat(v interface{}) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err == nil {
			return f
		}
		return 0
	default:
		return 0
	}
}
