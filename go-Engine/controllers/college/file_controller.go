package college

import (
	"context"
	"net/http"
	"strings"
	"time"

	"gobackend/config"
	collegesvc "gobackend/services/college"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
)

// findApprovedCollegeDoc resolves a requested name or slug to the approved
// college_details document. Name matching is case-insensitive and treats
// spaces/hyphens/underscores/dots as separators, so "ADA UNIVERSITY"
// (derived from the /college-details/ADA-UNIVERSITY URL) matches the stored
// "ADA University" record.
func findApprovedCollegeDoc(ctx context.Context, requested string) (bson.M, error) {
	requested = normalizeIncomingName(requested)
	if requested == "" {
		return nil, errCollegeNotFound
	}
	doc, err := collegesvc.ResolveCollegeDoc(ctx, config.CollegeCollection, "college_name", requested, bson.M{"approval_status": "approved"})
	if err != nil {
		return nil, errCollegeNotFound
	}
	return doc, nil
}

var errCollegeNotFound = &collegeNotFoundError{}

type collegeNotFoundError struct{}

func (e *collegeNotFoundError) Error() string { return "college not found" }

// FindCollege serves GET /api/find-college?name=<name-or-slug> in the shape
// the frontend's scraper path expects: {found, college_name, country,
// sections/files} where the files are the stored per-section JSON payloads.
func FindCollege(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		name = r.URL.Query().Get("college_name")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	doc, err := findApprovedCollegeDoc(ctx, name)
	if err != nil {
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"found": false})
		return
	}
	files, _ := doc["files"].(bson.M)
	if files == nil {
		files = bson.M{}
	}
	go collegesvc.TrackCollegeSearch(fmtSprint(doc["college_name"]), fmtSprint(doc["country"]))
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"found":        true,
		"college_name": doc["college_name"],
		"country":      doc["country"],
		"slug":         doc["slug"],
		"sections":     files,
		"files":        files,
	})
}

// GetCollegeFile serves GET /api/file?college_name=<name>&file=<section>,
// returning that stored section JSON directly (e.g. file=ug.json or ug).
func GetCollegeFile(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("college_name")
	if name == "" {
		name = r.URL.Query().Get("name")
	}
	file := strings.TrimSpace(r.URL.Query().Get("file"))
	if name == "" || file == "" {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "college_name and file are required.")
		return
	}
	key := strings.ToLower(file)
	if !strings.HasSuffix(key, ".json") {
		key += ".json"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	doc, err := findApprovedCollegeDoc(ctx, name)
	if err != nil {
		respondCollegeNotFound(w)
		return
	}
	files, _ := doc["files"].(bson.M)
	for k, v := range files {
		if strings.EqualFold(k, key) {
			utils.RespondJSON(w, http.StatusOK, v)
			return
		}
	}
	respondCollegeNotFound(w)
}

func fmtSprint(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
