package studentsvc

import (
	"fmt"
	"strconv"
	"strings"

	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// highlightsFor picks up to five facts a student can actually use from the
// college's statistics and placement data. Everything is optional in the
// catalogue: a value is only shown when it is really present, so a sparse
// college shows fewer rows instead of "N/A" placeholders.
//
// Priority order (first match wins the slot):
//  1. total students
//  2. gender split
//  3. placement rate (latest year that publishes one)
//  4. graduates employed (latest year that publishes a number)
//  5. average package, top sector, or placed-gender split
//  6. a count breakdown (PG/UG/PhD) if slots remain
func highlightsFor(doc map[string]interface{}) []models.CollegeHighlight {
	const maxHighlights = 5

	out := make([]models.CollegeHighlight, 0, maxHighlights)
	add := func(label, value string) {
		if len(out) >= maxHighlights {
			return
		}
		value = strings.TrimSpace(value)
		if value == "" || value == "0" || value == "0%" || strings.EqualFold(value, "n/a") {
			return
		}
		out = append(out, models.CollegeHighlight{Label: label, Value: value})
	}

	// 1. Total students
	total := nestedInt(doc, "student_statistics_detail.total_enrollment", "student_statistics_detail.total_students")
	if total > 0 {
		add("Total students", humanInt(total))
	}

	// 2. Gender split
	male := nestedInt(doc, "student_statistics_detail.male_percent")
	female := nestedInt(doc, "student_statistics_detail.female_percent")
	if male > 0 || female > 0 {
		switch {
		case female > 0 && male > 0:
			add("Gender split", fmt.Sprintf("%d%% female · %d%% male", female, male))
		case female > 0:
			add("Female students", fmt.Sprintf("%d%%", female))
		default:
			add("Male students", fmt.Sprintf("%d%%", male))
		}
	}

	// Placement data comes in two shapes: flat fields (placement_rate_percent,
	// average_package, top_employers…) and year-wise tables. Try both.
	placementYear := asText(nested(doc, "placements.placement_season"))
	if placementYear == "" {
		placementYear = asText(nested(doc, "placements.latest_year"))
	}

	// 3. Placement rate
	rate := nestedInt(doc, "placements.placement_rate_percent", "placements.employment_rate_percent")
	rateYear := placementYear
	if rate == 0 {
		rate, rateYear = latestRate(doc)
	}
	if rate > 0 {
		add("Placement rate", withYear(fmt.Sprintf("%d%%", rate), rateYear))
	}

	// 4. Average package
	if pkg := firstPackage(doc); pkg != "" {
		add("Average package", pkg)
	}

	// 5. Top employer / recruiter
	if name := firstOf(nested(doc, "placements.top_employers"), nested(doc, "top_recruiters"), nested(doc, "placements.top_recruiters")); name != "" {
		add("Top recruiter", name)
	}

	// 6. Graduates employed
	if employed, year := graduatesEmployed(doc); employed > 0 {
		add("Graduates employed", withYear(humanInt(employed), year))
	}

	// 7. Companies that visited
	if n, year := companiesVisited(doc); n > 0 {
		add("Companies visited", withYear(humanInt(n), year))
	}

	// 8. Top sector with a published percentage
	for _, row := range append(mapSlice(nested(doc, "placements.sector_breakdown")),
		mapSlice(nested(doc, "sector_wise_placement_last_3_years"))...) {
		if pct := toInt(row["percentage"]); pct > 0 {
			if sector := asText(row["sector"]); sector != "" {
				add("Top sector", fmt.Sprintf("%s %d%%", sector, pct))
				break
			}
		}
	}

	// 9. Placed by gender
	for _, row := range append(mapSlice(nested(doc, "placements.gender_based_placements")),
		mapSlice(nested(doc, "gender_based_placement_last_3_years"))...) {
		f, m := toInt(row["female_percent"]), toInt(row["male_percent"])
		if f > 0 || m > 0 {
			add("Placed by gender", fmt.Sprintf("%d%% female · %d%% male", f, m))
			break
		}
	}

	// 10. Level breakdown fills any remaining slot
	if len(out) < maxHighlights {
		parts := make([]string, 0, 3)
		if v := nestedInt(doc, "student_statistics_detail.pg_students"); v > 0 {
			parts = append(parts, humanInt(v)+" PG")
		}
		if v := nestedInt(doc, "student_statistics_detail.ug_students"); v > 0 && len(parts) < 2 {
			parts = append(parts, humanInt(v)+" UG")
		}
		if v := nestedInt(doc, "student_statistics_detail.phd_students"); v > 0 && len(parts) < 2 {
			parts = append(parts, humanInt(v)+" PhD")
		}
		if len(parts) > 0 {
			add("Students by level", strings.Join(parts, " · "))
		}
	}

	return out
}

// latestRate scans the year-wise placement tables for the newest rate.
func latestRate(doc map[string]interface{}) (int, string) {
	rows := append(mapSlice(nested(doc, "placements.employment_statistics_3year")),
		mapSlice(nested(doc, "placements.placement_statistics_3year"))...)
	best, bestYear := 0, ""
	for _, row := range rows {
		r := toInt(row["employment_rate_percent"])
		if r == 0 {
			r = toInt(row["placement_rate_percent"])
		}
		if r > 0 {
			if y := yearOf(row); y >= bestYear {
				best, bestYear = r, y
			}
		}
	}
	return best, bestYear
}

func graduatesEmployed(doc map[string]interface{}) (int, string) {
	rows := append(mapSlice(nested(doc, "placements.employment_statistics_3year")),
		mapSlice(nested(doc, "placements.placement_statistics_3year"))...)
	best, bestYear := 0, ""
	for _, row := range rows {
		if v := toInt(row["graduates_employed"]); v > 0 {
			if y := yearOf(row); y >= bestYear {
				best, bestYear = v, y
			}
		}
	}
	return best, bestYear
}

func companiesVisited(doc map[string]interface{}) (int, string) {
	if n := nestedInt(doc, "placements.companies_visited", "placements.total_companies_visited", "total_companies_visited"); n > 0 {
		return n, asText(nested(doc, "placements.latest_year"))
	}
	best, bestYear := 0, ""
	for _, row := range mapSlice(nested(doc, "placements.placement_statistics_3year")) {
		if v := toInt(row["companies_count"]); v > 0 {
			if y := yearOf(row); y >= bestYear {
				best, bestYear = v, y
			}
		}
	}
	return best, bestYear
}

func yearOf(row map[string]interface{}) string {
	if y := asText(row["academic_year"]); y != "" {
		return y
	}
	return asText(row["year"])
}

// firstPackage returns a short, readable salary figure.
func firstPackage(doc map[string]interface{}) string {
	candidates := []interface{}{
		nested(doc, "placements.average_package"),
		nested(doc, "placements.average_starting_salary"),
	}
	for _, row := range append(mapSlice(nested(doc, "placements.salary_comparison")),
		mapSlice(nested(doc, "placement_comparison_last_3_years"))...) {
		candidates = append(candidates, row["average_package"])
	}
	for _, c := range candidates {
		if v := shortMoney(asText(c)); v != "" {
			return v
		}
	}
	return ""
}

// shortMoney keeps "AUD 87,500" and drops the explanatory tail.
func shortMoney(v string) string {
	if v == "" {
		return ""
	}
	if i := strings.Index(v, " ("); i > 0 {
		v = v[:i]
	}
	if len(v) > 48 {
		v = v[:45] + "…"
	}
	return strings.TrimSpace(v)
}

func firstOf(values ...interface{}) string {
	for _, v := range values {
		switch list := v.(type) {
		case string:
			if s := strings.TrimSpace(list); s != "" {
				return s
			}
		default:
			for _, item := range asAnySlice(v) {
				if s := asText(item); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func asAnySlice(v interface{}) []interface{} {
	switch list := v.(type) {
	case primitive.A: // the driver's decoded array type
		return list
	case []interface{}:
		return list
	case []string:
		out := make([]interface{}, len(list))
		for i, s := range list {
			out[i] = s
		}
		return out
	}
	return nil
}

func withYear(value, year string) string {
	if strings.TrimSpace(year) == "" {
		return value
	}
	return fmt.Sprintf("%s (%s)", value, year)
}

// asText accepts the string/number shapes the scraped documents use.
func asText(v interface{}) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case int32:
		return strconv.FormatInt(int64(val), 10)
	case int64:
		return strconv.FormatInt(val, 10)
	}
	return ""
}

func toInt(v interface{}) int {
	switch val := v.(type) {
	case float64:
		return int(val)
	case int:
		return val
	case int32:
		return int(val)
	case int64:
		return int(val)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(val))
		if err != nil {
			return 0
		}
		return n
	}
	return 0
}

// humanInt formats 39916 as "39,916".
func humanInt(n int) string {
	if n == 0 {
		return "0"
	}
	negative := n < 0
	if negative {
		n = -n
	}
	digits := strconv.Itoa(n)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	if negative {
		return "-" + b.String()
	}
	return b.String()
}
