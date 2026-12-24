package college

import (
	"strings"
)

// All12Sections defines the sections the frontend cares about: the 4 academic
// previews, the 7 DeepSeek detail sections, plus rankings.
var All12Sections = []string{
	"ug", "pg", "phd", "departments", "scholarships",
	"overview", "admissions", "fees", "campus", "rankings", "placements", "statistics",
}

// deepSeekSectionKeys maps a status key onto its key inside doc["deepseek"].
var deepSeekSectionKeys = map[string]string{
	"overview":     "overview",
	"admissions":   "admissions",
	"campus":       "campus",
	"fees":         "fees",
	"scholarships": "scholarships",
	"placements":   "placements",
	"statistics":   "student_statistics",
	"rankings":     "rankings",
}

// CheckCollegeSectionsStatus reports which sections are present in a stored
// college document.
//
// The seven detail sections are read from doc["deepseek"] — the raw DeepSeek
// schema payloads — because those are authoritative. Legacy flat fields are
// still honoured as a fallback so documents ingested before the DeepSeek
// migration keep working.
func CheckCollegeSectionsStatus(doc map[string]interface{}) (map[string]bool, bool) {
	status := make(map[string]bool, len(All12Sections))
	for _, s := range All12Sections {
		status[s] = false
	}

	if doc == nil {
		return status, false
	}

	ds, _ := doc["deepseek"].(map[string]interface{})
	// Legacy documents may store the raw sections at the root.
	rootSections := doc

	for statusKey, dsKey := range deepSeekSectionKeys {
		if payload := sectionPayload(ds, dsKey); payload != nil {
			status[statusKey] = true
			continue
		}
		if payload := sectionPayload(rootSections, dsKey); payload != nil {
			status[statusKey] = true
		}
	}

	// Legacy compatibility fields (pre-DeepSeek documents).
	if ab, ok := doc["about"].(string); ok && len(strings.TrimSpace(ab)) > 20 {
		status["overview"] = true
	}
	// Canonical 12-section storage: section payloads live in files/*.json.
	// Legacy/imported documents do not always mirror them into the flattened
	// top-level fields (e.g. scholarships.json -> scholarships_all/detail),
	// which previously made those tabs look unscanned even with full data.
	if files, ok := doc["files"].(map[string]interface{}); ok {
		// Overview needs actual summary text, not just an empty wrapper.
		if raw, ok := files["overview.json"].(map[string]interface{}); ok {
			body := raw
			if inner, ok := raw["overview"].(map[string]interface{}); ok && len(inner) > 0 {
				body = inner
			}
			for _, key := range []string{"about", "summary"} {
				if v, ok := body[key].(string); ok && len(strings.TrimSpace(v)) > 20 {
					status["overview"] = true
				}
			}
		}

		fileSections := map[string]struct {
			file string
			keys []string
		}{
			"admissions":   {"admissions.json", []string{"admissions"}},
			"campus":       {"campus.json", []string{"campus"}},
			"fees":         {"fees.json", []string{"fees"}},
			"scholarships": {"scholarships.json", []string{"scholarships", "government_scholarships"}},
			"placements":   {"placements.json", []string{"placements", "placement_rate_percent", "average_package", "highest_package", "median_package"}},
			"rankings":     {"rankings.json", []string{"rankings"}},
			"statistics":   {"student_statistics.json", []string{"student_statistics"}},
		}
		for section, spec := range fileSections {
			if status[section] {
				continue
			}
			raw, ok := files[spec.file].(map[string]interface{})
			if !ok {
				continue
			}
			for _, key := range spec.keys {
				if statusValuePresent(raw[key]) {
					status[section] = true
					break
				}
			}
		}
	}
	if sd, ok := doc["student_statistics_detail"].(map[string]interface{}); ok && len(sd) > 0 {
		if sd["total_enrollment"] != nil || sd["ug_students"] != nil || sd["female_percent"] != nil {
			status["statistics"] = true
		}
	}
	if pl, ok := doc["placements"].(map[string]interface{}); ok && len(pl) > 0 {
		if pl["average_package"] != nil || pl["highest_package"] != nil || pl["median_package"] != nil ||
			pl["top_recruiters"] != nil || pl["placement_rate_percent"] != nil {
			status["placements"] = true
		}
	}
	if fby, ok := doc["fees_by_year"].([]interface{}); ok && len(fby) > 0 {
		status["fees"] = true
	}
	if rk, ok := doc["rankings"].(map[string]interface{}); ok && len(rk) > 0 {
		if rk["nirf_rank_or_band"] != nil || rk["qs_world_rank"] != nil || rk["the_world_rank"] != nil ||
			rk["naac_grade"] != nil || rk["nirf_2025"] != nil || rk["nirf_rank"] != nil {
			status["rankings"] = true
		}
	}

	// Academic previews come from the file-based UG/PG/PhD pipeline.
	status["ug"] = hasPrograms(doc, "ug_programs", "courses", "ug")
	status["pg"] = hasPrograms(doc, "pg_programs", "pg")
	status["phd"] = hasPrograms(doc, "phd_programs", "phd")
	status["departments"] = hasPrograms(doc, "departments")

	return status, status["statistics"]
}

// sectionPayload returns a non-empty section document from a section map.
func sectionPayload(sections map[string]interface{}, key string) map[string]interface{} {
	if sections == nil {
		return nil
	}
	if payload, ok := sections[key].(map[string]interface{}); ok && len(payload) > 0 {
		return payload
	}
	return nil
}

// statusValuePresent reports whether a files/*.json section value holds real
// content (non-empty list, map, or text longer than a stub).
func statusValuePresent(v interface{}) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return len(strings.TrimSpace(x)) > 2
	case []interface{}:
		return len(x) > 0
	case []string:
		return len(x) > 0
	case map[string]interface{}:
		return len(x) > 0
	case float64:
		return x != 0
	case int:
		return x != 0
	case bool:
		return true
	default:
		return v != nil
	}
}

// hasPrograms reports whether any of the given keys holds a non-empty
// list/object.
func hasPrograms(doc map[string]interface{}, keys ...string) bool {
	for _, key := range keys {
		switch v := doc[key].(type) {
		case []interface{}:
			if len(v) > 0 {
				return true
			}
		case map[string]interface{}:
			if items, ok := v["items"].([]interface{}); ok && len(items) > 0 {
				return true
			}
			if len(v) > 0 {
				return true
			}
		}
	}
	return false
}
