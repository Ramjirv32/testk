package collegesvc

import (
	"log"
	"strings"

	"gobackend/services/realtime"
)

// CollegeValidationRequest is the input from frontend for college validation
type CollegeValidationRequest struct {
	CollegeName string `json:"college_name"`
	Country     string `json:"country"`
	City        string `json:"city"`
}

// CollegeValidationResponse is the validated college info
type CollegeValidationResponse struct {
	Name     string `json:"name"`
	Country  string `json:"country"`
	Location string `json:"location"`
	IsValid  bool   `json:"is_valid"`
	Error    string `json:"error,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// ValidateCollegeName normalizes a college name using the database.
// When the college is unknown it passes the input straight through so the
// DeepSeek extraction pipeline can resolve the canonical name.
func ValidateCollegeName(req CollegeValidationRequest) CollegeValidationResponse {
	log.Printf(" Validating college name: %s (Country: %s, Location: %s)", req.CollegeName, req.Country, req.City)

	collegeName := strings.TrimSpace(req.CollegeName)
	country := strings.TrimSpace(req.Country)
	location := strings.TrimSpace(req.City)

	if collegeName == "" {
		return CollegeValidationResponse{
			IsValid: false,
			Error:   "College name cannot be empty",
			Reason:  "No college name provided",
		}
	}

	// Try to find in database first (case-insensitive)
	dbCollege, dbErr := GetCollegeFromCache(collegeName)
	if dbErr == nil && dbCollege != nil {
		log.Printf(" College found in database: %s", dbCollege.CollegeName)
		return CollegeValidationResponse{
			IsValid:  true,
			Name:     dbCollege.CollegeName,
			Country:  dbCollege.Country,
			Location: dbCollege.Location,
		}
	}

	// Not in the database: defer name resolution to the DeepSeek extraction pipeline.
	log.Printf(" College not in database; deferring name resolution to DeepSeek extraction")
	return CollegeValidationResponse{
		IsValid:  true,
		Name:     collegeName,
		Country:  country,
		Location: location,
	}
}

// NotifyPipelineCompleteWithID broadcasts a pipeline-complete event to clients.
func NotifyPipelineCompleteWithID(officialName, pipelineID string) {
	log.Printf(" [Scraper Complete] Notifying clients that pipeline is complete for: %s", officialName)
	realtime.BroadcastCollegeScrapingUpdate(officialName, "pipeline_complete", map[string]interface{}{
		"college_name": officialName,
		"pipeline_id":  pipelineID,
	})
}
