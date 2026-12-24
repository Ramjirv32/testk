package student

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/pdf"
	"gobackend/utils"

	"github.com/gorilla/mux"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// DownloadCareerSurveyPDF — GET /api/career-survey/{id}/pdf
//
// Port of UserProfileController::downloadResultsPdf: same report content, a
// dependency-free PDF instead of dompdf.
func DownloadCareerSurveyPDF(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	if uid == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	id := mux.Vars(r)["id"]
	if id == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing survey id"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	coll := config.TruDB.Collection("pescio_results")
	var result models.PescioTestResult
	err := coll.FindOne(ctx, bson.M{"_id": id, "user_id": uid}).Decode(&result)
	if errors.Is(err, mongo.ErrNoDocuments) {
		// Older rows may store _id as an ObjectID; try that before giving up.
		if oid, convErr := primitive.ObjectIDFromHex(id); convErr == nil {
			err = coll.FindOne(ctx, bson.M{"_id": oid, "user_id": uid}).Decode(&result)
		}
	}
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Survey result not found"})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the survey result"})
		return
	}

	completed := "Not recorded"
	if !result.CompletedAt.IsZero() {
		completed = result.CompletedAt.Format("2 Jan 2006 15:04")
	} else if !result.CreatedAt.IsZero() {
		completed = result.CreatedAt.Format("2 Jan 2006 15:04")
	}

	sections := []pdf.Section{
		{Heading: "Candidate", Lines: []string{
			fmt.Sprintf("Name: %s", fallback(result.Name, "-")),
			fmt.Sprintf("Email: %s", fallback(result.Email, "-")),
			fmt.Sprintf("Completed: %s", completed),
		}},
		{Heading: "Overall Score", Lines: []string{
			fmt.Sprintf("Score: %d / %d", result.TotalScore, result.MaxScore),
			fmt.Sprintf("Percentage: %.1f%%", result.Percentage),
			fmt.Sprintf("Top category: %s", fallback(result.TopCategory, "Not recorded")),
		}},
		{Heading: "RIASEC Dimension Scores", Lines: []string{
			fmt.Sprintf("Practical: %d", result.PracticalScore),
			fmt.Sprintf("Investigative: %d", result.InvestigativeScore),
			fmt.Sprintf("Creative: %d", result.CreativeScore),
			fmt.Sprintf("Social: %d", result.SocialScore),
			fmt.Sprintf("Enterprising: %d", result.EnterprisingScore),
			fmt.Sprintf("Organisational: %d", result.OrganisationalScore),
		}},
		{Heading: "Interpretation", Lines: []string{fallback(result.Interpretation, "No interpretation recorded.")}},
	}

	doc := pdf.BuildReport("Career Interest Survey Results", sections)

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="career-evaluation-results.pdf"`)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(doc)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(doc)
}

func fallback(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
