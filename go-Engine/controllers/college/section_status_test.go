package college

import "testing"

// The 12-section contract stores the summary in
// files["overview.json"].overview.about. Section status must mark overview
// complete from that location, not only from the flattened top-level about.
func TestOverviewStatusFromFilesSection(t *testing.T) {
	t.Run("nested overview.about", func(t *testing.T) {
		doc := map[string]interface{}{
			"files": map[string]interface{}{
				"overview.json": map[string]interface{}{
					"college_name": "Example University",
					"overview": map[string]interface{}{
						"about": "A long enough overview summary that clearly describes the institution.",
					},
				},
			},
		}
		status, _ := CheckCollegeSectionsStatus(doc)
		if !status["overview"] {
			t.Fatal("overview section not detected from files[\"overview.json\"].overview.about")
		}
	})

	t.Run("flat overview.json body", func(t *testing.T) {
		doc := map[string]interface{}{
			"files": map[string]interface{}{
				"overview.json": map[string]interface{}{
					"summary": "A summary stored directly on the overview file body, long enough.",
				},
			},
		}
		status, _ := CheckCollegeSectionsStatus(doc)
		if !status["overview"] {
			t.Fatal("overview section not detected from files[\"overview.json\"].summary")
		}
	})

	t.Run("empty files overview is not complete", func(t *testing.T) {
		doc := map[string]interface{}{
			"files": map[string]interface{}{
				"overview.json": map[string]interface{}{
					"overview": map[string]interface{}{"about": ""},
				},
			},
		}
		status, _ := CheckCollegeSectionsStatus(doc)
		if status["overview"] {
			t.Fatal("empty overview was reported complete")
		}
	})

	t.Run("scholarships from files without flattened fields", func(t *testing.T) {
		doc := map[string]interface{}{
			"files": map[string]interface{}{
				"scholarships.json": map[string]interface{}{
					"scholarships": []interface{}{map[string]interface{}{"name": "Merit award"}},
				},
			},
		}
		status, _ := CheckCollegeSectionsStatus(doc)
		if !status["scholarships"] {
			t.Fatal("scholarships section not detected from files[\"scholarships.json\"].scholarships")
		}
	})

	t.Run("flat placements keys count as complete", func(t *testing.T) {
		doc := map[string]interface{}{
			"files": map[string]interface{}{
				"placements.json": map[string]interface{}{
					"placement_rate_percent": 82.0,
				},
			},
		}
		status, _ := CheckCollegeSectionsStatus(doc)
		if !status["placements"] {
			t.Fatal("placements section not detected from flat placement_rate_percent")
		}
	})
}
