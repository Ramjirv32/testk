package studentsvc

import (
	"context"
	"fmt"

	"gobackend/models"
)

// glanceMetric is one slice of the "at a glance" pie together with the value
// shown beside it. Chart and legend are built from the same list so the colours
// always line up with the facts the student reads.
type glanceMetric struct {
	label   string
	value   int
	display string
}

// glanceFor builds the per-college pie/legend panel.
//
// Students come first: total, gender split, international share and academic
// staff, then the level breakdown. Only when the student block cannot fill
// five slices are placement figures used, exactly as the dashboard expects.
// Everything is optional in the catalogue, so a sparse college shows fewer
// slices instead of zero/"N/A" placeholders.
func glanceFor(doc map[string]interface{}) (*models.DashboardChart, []models.CollegeHighlight) {
	const maxSlices = 5

	total := nestedInt(doc,
		"student_statistics_detail.total_enrollment",
		"student_statistics_detail.total_students",
	)
	if total == 0 {
		total = nestedInt(doc, "student_statistics_detail.undergraduate_students") +
			nestedInt(doc, "student_statistics_detail.postgraduate_students")
	}

	metrics := make([]glanceMetric, 0, maxSlices)
	add := func(label string, value int, display string) {
		if len(metrics) >= maxSlices || value <= 0 {
			return
		}
		metrics = append(metrics, glanceMetric{label: label, value: value, display: display})
	}

	female := nestedInt(doc, "student_statistics_detail.gender_ratio.total_female")
	if female == 0 {
		if pct := nestedInt(doc,
			"student_statistics_detail.female_percent",
			"student_statistics_detail.gender_ratio.female_percent",
		); pct > 0 && total > 0 {
			female = total * pct / 100
		}
	}
	male := nestedInt(doc, "student_statistics_detail.gender_ratio.total_male")
	if male == 0 {
		if pct := nestedInt(doc,
			"student_statistics_detail.male_percent",
			"student_statistics_detail.gender_ratio.male_percent",
		); pct > 0 && total > 0 {
			male = total * pct / 100
		}
	}
	if male == 0 && total > 0 && female > 0 {
		male = total - female
	}

	if total > 0 {
		add("Total students", total, humanInt(total))
	}
	if female > 0 {
		display := humanInt(female)
		if total > 0 {
			display = fmt.Sprintf("%s (%d%%)", humanInt(female), female*100/total)
		}
		add("Female students", female, display)
	}
	if male > 0 {
		display := humanInt(male)
		if total > 0 {
			display = fmt.Sprintf("%s (%d%%)", humanInt(male), male*100/total)
		}
		add("Male students", male, display)
	}

	// state_diversity.international is a percentage in the detailed statistics
	// block and a headcount in the flat detail block; normalise it.
	if international := nestedInt(doc,
		"student_statistics_detail.state_diversity.international",
		"student_statistics.data.student_demographics.state_diversity.international",
	); international > 0 {
		if international <= 100 && total > 100 {
			pct := international
			international = total * pct / 100
			if international > 0 {
				add("International students", international, fmt.Sprintf("%s (%d%%)", humanInt(international), pct))
			}
		} else {
			add("International students", international, humanInt(international))
		}
	}

	if staff := nestedInt(doc, "faculty_staff_detail.total_faculty", "faculty_staff"); staff > 0 {
		add("Academic staff", staff, humanInt(staff))
	}

	// Student level breakdown fills any remaining student-side slot before
	// placement data is considered.
	for _, level := range []struct{ label, path string }{
		{"Undergraduate students", "student_statistics_detail.ug_students"},
		{"Postgraduate students", "student_statistics_detail.pg_students"},
		{"PhD researchers", "student_statistics_detail.phd_students"},
	} {
		if v := nestedInt(doc, level.path); v > 0 {
			add(level.label, v, humanInt(v))
		}
	}

	// Placement fallback: only reached when fewer than five student metrics
	// were available.
	rate, rateYear := latestRate(doc)
	if rate == 0 {
		rate = nestedInt(doc, "placements.placement_rate_percent", "placements.employment_rate_percent")
		if rateYear == "" {
			rateYear = asText(nested(doc, "placements.placement_season"))
		}
		if rateYear == "" {
			rateYear = asText(nested(doc, "placements.latest_year"))
		}
	}
	if rate > 0 {
		add("Placement rate", rate, withYear(fmt.Sprintf("%d%%", rate), rateYear))
	}
	if employed, year := graduatesEmployed(doc); employed > 0 {
		add("Graduates employed", employed, withYear(humanInt(employed), year))
	}
	if n, year := companiesVisited(doc); n > 0 {
		add("Companies visited", n, withYear(humanInt(n), year))
	}
	if n := nestedInt(doc, "placements.total_students_placed"); n > 0 {
		add("Students placed", n, humanInt(n))
	}
	if n := nestedInt(doc, "placements.total_offers"); n > 0 {
		add("Total offers", n, humanInt(n))
	}

	if len(metrics) == 0 {
		return nil, nil
	}

	chart := &models.DashboardChart{
		Labels: make([]string, 0, len(metrics)),
		Data:   make([]int, 0, len(metrics)),
	}
	highlights := make([]models.CollegeHighlight, 0, len(metrics))
	for _, m := range metrics {
		chart.Labels = append(chart.Labels, m.label)
		chart.Data = append(chart.Data, m.value)
		highlights = append(highlights, models.CollegeHighlight{Label: m.label, Value: m.display})
	}
	return chart, highlights
}

// mergeCollegeDoc overlays the placement/statistics extras on the lean
// candidate document without mutating the caller's map.
func mergeCollegeDoc(doc, extra map[string]interface{}) map[string]interface{} {
	if len(extra) == 0 {
		return doc
	}
	merged := make(map[string]interface{}, len(doc)+len(extra))
	for k, v := range doc {
		merged[k] = v
	}
	for k, v := range extra {
		merged[k] = v
	}
	return merged
}

// buildGlances produces the per-college "at a glance" data for the shortlist
// dropdown. docs and rows must be in the same order.
func buildGlances(ctx context.Context, docs []map[string]interface{}, rows []models.ShortlistUniversity) []models.CollegeGlance {
	n := len(rows)
	if len(docs) < n {
		n = len(docs)
	}
	out := make([]models.CollegeGlance, 0, n)
	for i := 0; i < n; i++ {
		merged := docs[i]
		if extra, err := fetchCollegeExtras(ctx, idString(merged["_id"])); err == nil && len(extra) > 0 {
			merged = mergeCollegeDoc(merged, extra)
		}
		chart, highlights := glanceFor(merged)
		out = append(out, models.CollegeGlance{
			CollegeID:   rows[i].ID,
			CollegeName: rows[i].Name,
			Chart:       chart,
			Highlights:  highlights,
		})
	}
	return out
}

func candidateDocs(cands []shortlistCandidate) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(cands))
	for _, c := range cands {
		out = append(out, c.doc)
	}
	return out
}
