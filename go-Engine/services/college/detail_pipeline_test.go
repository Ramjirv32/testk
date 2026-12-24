package collegesvc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFullCollegeBundleComplete(t *testing.T) {
	dir := t.TempDir()
	required := []string{
		"ug.json", "pg.json", "phd.json", "scholarships.json",
		"placements.json", "studentstats.json", "admissions.json",
		"departments.json", "infrastructure_accommodations.json",
		"online.json", "alumni.json", "portals.json", "about.json",
	}
	for _, name := range required {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"ok":true}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !fullCollegeBundleComplete(dir) {
		t.Fatal("expected all six InitialThree branches to be complete")
	}
	if err := os.Remove(filepath.Join(dir, "about.json")); err != nil {
		t.Fatal(err)
	}
	if fullCollegeBundleComplete(dir) {
		t.Fatal("about branch must be required")
	}
}

func TestSectionForFullCollegeFile(t *testing.T) {
	// Current ingest contract: the section key is the file stem (ug, about,
	// student_stats, ...) so the 12-section frontend can read files[key].
	tests := map[string]string{
		"ug.json":                            "ug",
		"placements.json":                    "placements",
		"studentstats.json":                  "student_stats",
		"infrastructure_accommodations.json": "infrastructure",
		"about.json":                         "about",
	}
	for filename, want := range tests {
		if got := sectionForFullCollegeFile(filename); got != want {
			t.Fatalf("%s: got %s, want %s", filename, got, want)
		}
	}
}
