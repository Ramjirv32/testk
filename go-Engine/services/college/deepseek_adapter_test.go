package collegesvc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"gobackend/models"
)

// deepSeekSampleDir points at the DeepSeek extraction output for a single college.
func deepSeekSampleDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("DEEPSEEK_SAMPLE_DIR")
	if dir == "" {
		dir = filepath.Join("..", "..", "..", "..", "data", "2027", "India", "Kumaraguru College of Technology")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("DeepSeek sample data not available at %s", dir)
	}
	return dir
}

func loadDeepSeekSections(t *testing.T) map[string]map[string]interface{} {
	t.Helper()
	dir := deepSeekSampleDir(t)
	sections := make(map[string]map[string]interface{})
	for _, name := range DeepSeekSections {
		raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
		if err != nil {
			continue
		}
		var doc map[string]interface{}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("invalid JSON in %s.json: %v", name, err)
		}
		sections[name] = doc
	}
	if len(sections) == 0 {
		t.Skip("no DeepSeek section files found")
	}
	for _, name := range DeepSeekSections {
		if _, ok := sections[name]; !ok {
			t.Skipf("incomplete DeepSeek sample: %s.json missing (7-section phase)", name)
		}
	}
	return sections
}

func TestBuildDeepSeekStatsMapsAllSevenSections(t *testing.T) {
	sections := loadDeepSeekSections(t)
	stats := BuildDeepSeekStats("Kumaraguru College of Technology", "India", "Coimbatore", sections)

	if stats.CollegeName != "Kumaraguru College of Technology" {
		t.Fatalf("unexpected college name: %q", stats.CollegeName)
	}
	if stats.Country != "India" {
		t.Fatalf("unexpected country: %q", stats.Country)
	}
	if len(stats.DeepSeek) != len(sections) {
		t.Fatalf("expected %d raw sections, got %d", len(sections), len(stats.DeepSeek))
	}

	if stats.StudentStatsDetail.TotalEnrollment == 0 {
		t.Error("expected total enrollment from student_statistics")
	}
	if stats.StudentStatsDetail.UGStudents == 0 {
		t.Error("expected UG students from student_statistics")
	}
	if stats.FacultyStaffDetail.TotalFaculty == 0 {
		t.Error("expected faculty count from overview.faculty_staff_detail")
	}
	if stats.Fees.UG.Currency == "" {
		t.Error("expected UG fee currency")
	}
	if len(stats.ScholarshipsDetail) == 0 {
		t.Error("expected scholarship items")
	}
	if len(stats.PlacementComparison) == 0 {
		t.Error("expected 3-year placement comparison")
	}
	if len(stats.SectorPlacement) == 0 {
		t.Error("expected sector breakdown")
	}
	if len(stats.TopRecruiters) == 0 {
		t.Error("expected top recruiters")
	}
	if stats.Placements.PackageCurrency == "" {
		t.Error("expected placement currency")
	}
}

func TestMergeDeepSeekStatsKeepsCourseFiles(t *testing.T) {
	sections := loadDeepSeekSections(t)
	incoming := BuildDeepSeekStats("Kumaraguru College of Technology", "India", "Coimbatore", sections)

	existing := &models.CollegeStats{}
	existing.UGPrograms = []string{"B.E. CSE"}
	existing.Departments = []string{"Computer Science"}
	existing.Files = map[string]interface{}{"ug.json": map[string]interface{}{"courses": []interface{}{}}}
	existing.ApprovalStatus = "approved"

	merged := MergeDeepSeekStats(existing, incoming)

	if len(merged.UGPrograms) != 1 || merged.UGPrograms[0] != "B.E. CSE" {
		t.Fatalf("UG programs must be preserved, got %v", merged.UGPrograms)
	}
	if len(merged.Departments) != 1 {
		t.Fatalf("departments must be preserved, got %v", merged.Departments)
	}
	if merged.Files == nil {
		t.Fatal("files must be preserved")
	}
	if merged.ApprovalStatus != "approved" {
		t.Fatalf("approval status must be preserved, got %q", merged.ApprovalStatus)
	}
	if merged.StudentStatsDetail.TotalEnrollment == 0 {
		t.Fatal("DeepSeek student statistics should be merged in")
	}
}
