package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// CollegeRegistryItem represents an institution registered in the universal colleges catalog.
type CollegeRegistryItem struct {
	ID                primitive.ObjectID     `bson:"_id,omitempty" json:"id"`
	CollegeSlug       string                 `bson:"college_slug" json:"college_slug"`
	Name              string                 `bson:"name" json:"name"`
	Country           string                 `bson:"country" json:"country"`
	Sources           []string               `bson:"sources" json:"sources"`
	ExternalIDs       map[string]interface{} `bson:"external_ids,omitempty" json:"external_ids,omitempty"`
	Aliases           []string               `bson:"aliases,omitempty" json:"aliases,omitempty"`
	TargetYear        int                    `bson:"target_year" json:"target_year"`
	LastScrapedYear   int                    `bson:"last_scraped_year,omitempty" json:"last_scraped_year,omitempty"`
	LastScrapeStatus  string                 `bson:"last_scrape_status,omitempty" json:"last_scrape_status,omitempty"`
	ActiveScraping    bool                   `bson:"active_scraping,omitempty" json:"active_scraping"`
	Status            string                 `bson:"status,omitempty" json:"status"`
	CompletedSections int                    `bson:"completed_sections,omitempty" json:"completed_sections"`
	TotalSections     int                    `bson:"total_sections,omitempty" json:"total_sections"`
	Rank              string                 `bson:"rank,omitempty" json:"rank,omitempty"`
	IsQSRanked        bool                   `bson:"is_qs_ranked,omitempty" json:"is_qs_ranked,omitempty"`
	Website           string                 `bson:"website,omitempty" json:"website,omitempty"`
	CreatedAt         time.Time              `bson:"created_at" json:"created_at"`
	UpdatedAt         time.Time              `bson:"updated_at" json:"updated_at"`
}

// RegistryFilterParams contains query parameters for filtering colleges in the admin registry.
type RegistryFilterParams struct {
	Page       int    `json:"page"`
	Limit      int    `json:"limit"`
	Search     string `json:"search"`
	Country    string `json:"country"`
	Source     string `json:"source"`
	TargetYear int    `json:"target_year"`
}

// RegistryCounts holds the unfiltered per-source catalog totals rendered as badges on the admin dashboard tabs (R01/R20).
type RegistryCounts struct {
	All   int64 `json:"all"`
	QS    int64 `json:"qs"`
	Excel int64 `json:"excel"`
}

// RegistryListResponse represents the paginated response for the colleges registry.
type RegistryListResponse struct {
	Total      int64    `json:"total"`
	Page       int      `json:"page"`
	Limit      int      `json:"limit"`
	TotalPages int      `json:"total_pages"`
	TargetYear int      `json:"target_year"`
	Countries  []string `json:"countries"`
	// CountriesComplete is false when the distinct-country query failed, which means
	// Countries is an incomplete (possibly empty) view of the catalog, not a truthful
	// "there are no countries" answer. Clients MUST NOT present it as complete (R20).
	CountriesComplete bool `json:"countries_complete"`
	// Counts is omitted entirely when a count query failed, so clients hide the
	// badge instead of showing a fabricated total (R01/R20).
	Counts *RegistryCounts `json:"counts,omitempty"`
	// Warnings carries human-readable notices about partially-failed queries.
	Warnings []string              `json:"warnings,omitempty"`
	Colleges []CollegeRegistryItem `json:"colleges"`
}

// CreateCollegeRegistryRequest is the payload for adding a new college manually.
type CreateCollegeRegistryRequest struct {
	Name       string `json:"name"`
	Country    string `json:"country"`
	Website    string `json:"website,omitempty"`
	TargetYear int    `json:"target_year,omitempty"`
}
