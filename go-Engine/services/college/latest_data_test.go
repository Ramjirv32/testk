package collegesvc

import (
	"testing"

	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
)

func TestBuildCollegeDetailStudentStatsUsesLatestHistory(t *testing.T) {
	files := map[string]interface{}{
		"student_statistics.json": map[string]interface{}{
			"student_statistics": map[string]interface{}{
				"data": map[string]interface{}{
					"student_demographics": map[string]interface{}{
						"year":                   2025,
						"total_students":         1000,
						"undergraduate_students": 700,
						"postgraduate_students":  250,
						"phd_researchers":        50,
						"gender_ratio": map[string]interface{}{
							"male_percent":   40.0,
							"female_percent": 60.0,
						},
						"demographics_history_3yr": []interface{}{
							map[string]interface{}{"year": 2027, "total_students": 1200, "undergraduate_students": 800, "postgraduate_students": 300, "phd_researchers": 100},
							map[string]interface{}{"year": 2026, "total_students": 1100, "undergraduate_students": 750, "postgraduate_students": 280, "phd_researchers": 70},
						},
					},
				},
			},
		},
	}
	doc := BuildCollegeDetail(files, "Test College", "India")
	detail, ok := doc["student_statistics_detail"].(interface{})
	if !ok || detail == nil {
		t.Fatal("student_statistics_detail missing")
	}
	stats := detail.(bson.M)
	if got := toInt(stats["total_enrollment"]); got != 1200 {
		t.Fatalf("total_enrollment = %d, want latest history 1200 (%v)", got, stats)
	}
	if got := toInt(stats["ug_students"]); got != 800 {
		t.Fatalf("ug_students = %d, want 800", got)
	}
}

func TestBuildCollegeDetailPlacementsUseLatestYear(t *testing.T) {
	files := map[string]interface{}{
		"placements.json": map[string]interface{}{
			"placements": map[string]interface{}{
				"placement_statistics_3year": []interface{}{
					map[string]interface{}{"year": 2025, "placement_rate_percent": 70.0},
					map[string]interface{}{"year": 2027, "placement_rate_percent": 90.0},
				},
				"salary_comparison": []interface{}{
					map[string]interface{}{"year": 2025, "median_package": "100"},
					map[string]interface{}{"year": 2027, "median_package": "200"},
				},
			},
		},
	}
	doc := BuildCollegeDetail(files, "Test College", "India")
	placements, _ := doc["placements"].(map[string]interface{})
	if placements == nil {
		t.Fatal("placements missing")
	}
	if got := toInt(placements["placement_rate_percent"]); got != 90 {
		t.Fatalf("placement_rate_percent = %d, want 90 (latest year)", got)
	}
	if got := toText(placements["median_package"]); got != "200" {
		t.Fatalf("median_package = %q, want 200 (latest year)", got)
	}
	if got := toInt(placements["latest_year"]); got != 2027 {
		t.Fatalf("latest_year = %d, want 2027", got)
	}
}

func TestSanitizeFeesByYearSortsNewestFirst(t *testing.T) {
	rows := sanitizeFeesByYear([]interface{}{
		map[string]interface{}{"year": 2026, "per_year_local": "100"},
		map[string]interface{}{"year": 2028, "per_year_local": "120"},
		map[string]interface{}{"year": 2027, "per_year_local": "110"},
	})
	if len(rows) != 3 {
		t.Fatalf("rows = %d", len(rows))
	}
	first := rows[0].(bson.M)
	if toInt(first["year"]) != 2028 {
		t.Fatalf("first fee year = %v, want 2028", first["year"])
	}
}

func TestSanitizeRankingHistorySortsNewestFirst(t *testing.T) {
	rows := sanitizeRankingHistory([]interface{}{
		map[string]interface{}{"year": 2025, "ranking_body": "QS"},
		map[string]interface{}{"year": 2027, "ranking_body": "QS"},
		map[string]interface{}{"year": 2026, "ranking_body": "QS"},
	})
	if len(rows) != 3 {
		t.Fatalf("rows = %d", len(rows))
	}
	if toInt(rows[0].(bson.M)["year"]) != 2027 {
		t.Fatalf("first ranking year = %v, want 2027", rows[0])
	}
}

func TestDeepSeekSectionStatusUsesFiles(t *testing.T) {
	stats := &models.CollegeStats{
		Files: map[string]interface{}{
			"overview.json":   map[string]interface{}{"about": "x"},
			"fees.json":       map[string]interface{}{"fees": map[string]interface{}{}},
			"placements.json": map[string]interface{}{"placements": map[string]interface{}{}},
		},
	}
	present, missing := deepSeekSectionStatusFromStats(stats)
	if len(present) != 3 {
		t.Fatalf("present = %v, want 3", present)
	}
	for _, sec := range []string{"overview", "fees", "placements"} {
		found := false
		for _, p := range present {
			if p == sec {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s not present: %v", sec, present)
		}
	}
	if len(missing) != len(DeepSeekSections)-3 {
		t.Fatalf("missing = %d, want %d", len(missing), len(DeepSeekSections)-3)
	}
}

func TestBuildCollegeDetailRankingsUseLatestPath(t *testing.T) {
	files := map[string]interface{}{
		"rankings.json": map[string]interface{}{
			"rankings": map[string]interface{}{
				"latest_year":   2025,
				"qs_world_rank": "600",
				"five_year_ranking_path": []interface{}{
					map[string]interface{}{"year": 2027, "ranking_body": "QS World", "category": "Overall", "rank_or_band": "450"},
					map[string]interface{}{"year": 2026, "ranking_body": "QS World", "category": "Overall", "rank_or_band": "500"},
				},
			},
		},
	}
	doc := BuildCollegeDetail(files, "Test College", "India")
	rankings := doc["rankings"].(bson.M)
	if got := toText(rankings["qs_world_rank"]); got != "450" {
		t.Fatalf("qs rank = %q, want latest path 450", got)
	}
	if got := toInt(rankings["latest_year"]); got != 2027 {
		t.Fatalf("latest_year = %d, want 2027", got)
	}
}

func TestNormalizeMyCollegeSections(t *testing.T) {
	got := normalizeMyCollegeSections([]string{"statistics", "ranking", "campus", "student_statistics"})
	if len(got) != 3 {
		t.Fatalf("sections = %v, want 3", got)
	}
	if got[0] != "student_statistics" || got[1] != "rankings" || got[2] != "campus" {
		t.Fatalf("normalization = %v", got)
	}
	all := normalizeMyCollegeSections([]string{"all"})
	if len(all) != 12 {
		t.Fatalf("all = %d, want 12", len(all))
	}
}
