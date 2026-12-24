package ragv2

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	DefaultCollectionV2 = "tru_college_sections_v2"
	DefaultAlias        = "tru_sections_current"
	EmbeddingDim        = 1024
	DefaultEmbedModel   = "mxbai-embed-large"
)

// PublicSections lists the 10 approved public college topics indexed into Qdrant v2.
var PublicSections = []string{
	"overview",
	"admissions",
	"programs",
	"placements",
	"rankings",
	"student_statistics",
	"scholarships",
	"campus",
	"departments",
	"fees",
}

// SectionPayload defines the validated Qdrant v2 payload schema.
type SectionPayload struct {
	CollegeID        string    `json:"college_id"`
	Slug             string    `json:"slug"`
	Name             string    `json:"name"`
	ShortName        string    `json:"short_name,omitempty"`
	Country          string    `json:"country"`
	City             string    `json:"city"`
	Section          string    `json:"section"`
	ChunkIndex       int       `json:"chunk_index"`
	SourceVersion    string    `json:"source_version"`
	EmbeddingVersion string    `json:"embedding_version"`
	ApprovalStatus   string    `json:"approval_status"`
	Text             string    `json:"text"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// DocIDHex normalizes a Mongo _id to a hex/string ID.
func DocIDHex(v interface{}) string {
	switch id := v.(type) {
	case primitive.ObjectID:
		return id.Hex()
	case string:
		return strings.TrimSpace(id)
	default:
		return ""
	}
}

func strVal(m bson.M, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func flattenMap(m map[string]interface{}, depth int) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		if !strings.HasPrefix(k, "_") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		if s := flattenText(m[k], depth+1); s != "" {
			parts = append(parts, k+": "+s)
		}
	}
	return strings.Join(parts, "; ")
}

func flattenText(v interface{}, depth int) string {
	if v == nil || depth > 4 {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strings.TrimSuffix(fmt.Sprintf("%.2f", x), ".00")
	case float32:
		return strings.TrimSuffix(fmt.Sprintf("%.2f", float64(x)), ".00")
	case int:
		return fmt.Sprintf("%d", x)
	case int32:
		return fmt.Sprintf("%d", x)
	case int64:
		return fmt.Sprintf("%d", x)
	case bool:
		if x {
			return "Yes"
		}
		return "No"
	case primitive.D:
		var parts []string
		for _, elem := range x {
			if strings.HasPrefix(elem.Key, "_") {
				continue
			}
			if s := flattenText(elem.Value, depth+1); s != "" {
				parts = append(parts, elem.Key+": "+s)
			}
		}
		return strings.Join(parts, "; ")
	case bson.M:
		return flattenMap(map[string]interface{}(x), depth)
	case map[string]interface{}:
		return flattenMap(x, depth)
	case primitive.A:
		return flattenText([]interface{}(x), depth)
	case []interface{}:
		var parts []string
		for _, item := range x {
			if s := flattenText(item, depth+1); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " | ")
	case []string:
		var parts []string
		for i, item := range x {
			if i >= 20 {
				break
			}
			if s := strings.TrimSpace(item); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " | ")
	case []bson.M:
		var parts []string
		for i, item := range x {
			if i >= 20 {
				break
			}
			if s := flattenText(item, depth+1); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " | ")
	case []primitive.D:
		var parts []string
		for i, item := range x {
			if i >= 20 {
				break
			}
			if s := flattenText(item, depth+1); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " | ")
	case []map[string]interface{}:
		var parts []string
		for i, item := range x {
			if i >= 20 {
				break
			}
			if s := flattenText(item, depth+1); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " | ")
	default:
		return ""
	}
}

func toBsonM(v interface{}) bson.M {
	switch m := v.(type) {
	case bson.M:
		return m
	case map[string]interface{}:
		return bson.M(m)
	case primitive.D:
		out := make(bson.M, len(m))
		for _, elem := range m {
			out[elem.Key] = elem.Value
		}
		return out
	default:
		return nil
	}
}

// ExtractSectionsAny normalizes primitive.D / bson.M / map[string]interface{} and calls ExtractSections.
func ExtractSectionsAny(doc interface{}, embedVersion string) []SectionPayload {
	return ExtractSections(toBsonM(doc), embedVersion)
}

// ExtractSections converts an approved college_details document into section-level payloads.
// Unapproved documents return nil so they never enter Qdrant.
func ExtractSections(doc bson.M, embedVersion string) []SectionPayload {
	status := strings.ToLower(strVal(doc, "approval_status"))
	if status != "approved" {
		return nil
	}
	cid := DocIDHex(doc["_id"])
	name := strVal(doc, "college_name", "name")
	slug := strVal(doc, "slug", "college_slug")
	shortName := strVal(doc, "short_name")
	country := strVal(doc, "country")
	city := strVal(doc, "city", "location")
	if cid == "" || name == "" {
		return nil
	}

	updatedAt := time.Now().UTC()
	if t, ok := doc["updated_at"].(primitive.DateTime); ok {
		updatedAt = t.Time().UTC()
	} else if t, ok := doc["updated_at"].(time.Time); ok {
		updatedAt = t.UTC()
	}
	sourceVer := updatedAt.Format("20060102T150405Z")

	sectionFields := map[string][]string{
		"overview":           {"about", "overview", "highlights", "established", "accreditations", "affiliations", "website"},
		"admissions":         {"admissions", "admission_process", "eligibility"},
		"programs":           {"ug_programs", "pg_programs", "phd_programs", "programs", "courses"},
		"placements":         {"placements", "gender_based_placement_last_3_years", "sector_wise_placement_last_3_years"},
		"rankings":           {"rankings", "qs_rank_order", "global_ranking"},
		"student_statistics": {"student_statistics", "studentstats", "total_students"},
		"scholarships":       {"scholarships"},
		"campus":             {"campus", "campus_area", "hostel_details", "infrastructure"},
		"departments":        {"departments_detail", "departments", "faculty_staff_detail"},
		"fees":               {"fees", "fees_by_year", "tuition"},
	}

	var out []SectionPayload
	for _, sec := range PublicSections {
		var chunks []string
		for _, field := range sectionFields[sec] {
			if val, ok := doc[field]; ok && val != nil {
				if txt := flattenText(val, 0); txt != "" {
					chunks = append(chunks, txt)
				}
			}
		}
		combined := strings.TrimSpace(strings.Join(chunks, "\n"))
		if combined == "" {
			combined = fmt.Sprintf("%s (%s, %s) — %s", name, city, country, sec)
		}
		header := fmt.Sprintf("College: %s | Country: %s | Section: %s\n", name, country, sec)
		textChunks := splitRuneChunks(combined, 800, 100)
		for idx, ch := range textChunks {
			out = append(out, SectionPayload{
				CollegeID:        cid,
				Slug:             slug,
				Name:             name,
				ShortName:        shortName,
				Country:          country,
				City:             city,
				Section:          sec,
				ChunkIndex:       idx,
				SourceVersion:    sourceVer,
				EmbeddingVersion: embedVersion,
				ApprovalStatus:   "approved",
				Text:             header + ch,
				UpdatedAt:        updatedAt,
			})
		}
	}
	return out
}

func splitRuneChunks(s string, chunkRunes, overlap int) []string {
	r := []rune(strings.TrimSpace(s))
	if len(r) == 0 {
		return nil
	}
	if len(r) <= chunkRunes {
		return []string{string(r)}
	}
	if overlap >= chunkRunes {
		overlap = chunkRunes / 4
	}
	var out []string
	step := chunkRunes - overlap
	for start := 0; start < len(r); start += step {
		end := start + chunkRunes
		if end > len(r) {
			end = len(r)
		}
		out = append(out, string(r[start:end]))
		if end == len(r) {
			break
		}
	}
	return out
}
