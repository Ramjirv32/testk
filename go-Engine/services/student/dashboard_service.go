package studentsvc

import (
	"log"

	"gobackend/models"
)

// GetDashboardSummary assembles the single payload the student dashboard needs.
// Each widget degrades independently: a missing subscription, survey or
// shortlist leaves that field empty instead of failing the whole response.
func GetDashboardSummary(userID string) (*models.DashboardSummary, error) {
	profile, err := GetProfile(userID)
	if err != nil {
		return nil, err
	}

	summary := &models.DashboardSummary{
		Profile:   profile,
		Shortlist: []models.ShortlistUniversity{},
	}

	surveysTaken, err := CountSurveys(userID)
	if err != nil {
		log.Printf("dashboard: survey count failed for %s: %v", userID, err)
	} else {
		summary.SurveysTaken = int(surveysTaken)
	}

	lastSurvey, err := LatestSurvey(userID)
	if err != nil {
		log.Printf("dashboard: last survey failed for %s: %v", userID, err)
	} else {
		summary.LastSurvey = lastSurvey
	}

	if lastSurvey != nil {
		// Rebuild from every stored field (rank band, level, scores, saved AI
		// recommendation). Passing only country+discipline used to show a
		// different shortlist than the survey itself.
		result, shortlistErr := ShortlistForSurvey(&models.StudentSurvey{
			ID:              lastSurvey.ID,
			UserID:          userID,
			CountryID:       lastSurvey.CountryID,
			DisciplineID:    lastSurvey.DisciplineID,
			DisciplineIDs:   lastSurvey.DisciplineIDs,
			IntakeTargeting: lastSurvey.IntakeTargeting,
			RankFilter:      lastSurvey.RankFilter,
			Scores:          lastSurvey.Scores,
			Academic:        lastSurvey.Academic,
			Recommendation:  lastSurvey.Recommendation,
			Priorities:      lastSurvey.Priorities,
			Answers:         lastSurvey.Answers,
			CreatedAt:       lastSurvey.CreatedAt,
		})
		if shortlistErr != nil {
			log.Printf("dashboard: shortlist failed for %s: %v", userID, shortlistErr)
		} else if result != nil {
			if result.Universities != nil {
				summary.Shortlist = result.Universities
			}
			summary.Chart = result.Chart
			summary.Highlights = result.Highlights
			summary.HighlightsFor = result.HighlightsFor
			summary.Tier = result.Tier
			summary.Note = joinNotes(result.RankNote, result.Note)
		}
	}

	subscription, err := CurrentSubscription(userID, surveysTaken)
	if err != nil {
		log.Printf("dashboard: subscription failed for %s: %v", userID, err)
	} else {
		summary.Subscription = subscription
	}

	summary.CareerSurvey = LatestCareerSurvey(userID)

	return summary, nil
}
