package testctrl

import (
	"net/http"

	assessmentsvc "gobackend/services/assessment"
	"gobackend/utils"
)

// GetTestConfig — GET /api/tests/config
// Public read-only metadata so the instructions screen and the client timer
// stop hardcoding question counts and durations. The server owns both.
func GetTestConfig(w http.ResponseWriter, r *http.Request) {
	order := []string{"mbti", "cognitive", "psychometric", "pescio", "behavioral"}
	tests := make([]map[string]interface{}, 0, len(order))
	for _, slug := range order {
		label := assessmentsvc.TestLabels[slug]
		if label == "" {
			label = slug
		}
		tests = append(tests, map[string]interface{}{
			"slug":          slug,
			"label":         label,
			"questions":     assessmentsvc.TestQuestionCounts[slug],
			"duration_mins": assessmentsvc.TestDurationsMins[slug],
		})
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"tests": tests})
}
