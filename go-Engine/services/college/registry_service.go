package collegesvc

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"
	"unicode"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var (
	nonAlphaNumSlugRegex = regexp.MustCompile(`[^a-z0-9]+`)
	slugTransformer      = transform.Chain(norm.NFKD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
)

// Sentinel errors for registry writes so callers can map a failure to the correct
// HTTP status instead of collapsing every outcome into 409 Conflict (R21).
var (
	// ErrDuplicateCollege signals that a college with the same slug is already registered.
	ErrDuplicateCollege = errors.New("college already registered")
	// ErrInvalidCollegeInput signals that the request payload cannot produce a valid registry item.
	ErrInvalidCollegeInput = errors.New("invalid college registry input")
)

// GenerateCollegeSlug generates a canonical, diacritic-stripped, normalized slug for any university name.
func GenerateCollegeSlug(name string) string {
	clean, _, _ := transform.String(slugTransformer, strings.TrimSpace(name))
	clean = strings.ToLower(clean)
	clean = nonAlphaNumSlugRegex.ReplaceAllString(clean, "_")
	return strings.Trim(clean, "_")
}

// GetCollegesRegistry returns a paginated, filtered list of registered institutions.
func GetCollegesRegistry(ctx context.Context, params models.RegistryFilterParams) (*models.RegistryListResponse, error) {
	if params.Page <= 0 {
		params.Page = 1
	}
	if params.Limit <= 0 || params.Limit > 200 {
		params.Limit = 50
	}
	if params.TargetYear <= 0 {
		params.TargetYear = time.Now().UTC().Year() + 1
	}

	filter := bson.M{}

	if strings.TrimSpace(params.Search) != "" {
		searchTerm := strings.TrimSpace(params.Search)
		pattern := primitive.Regex{Pattern: regexp.QuoteMeta(searchTerm), Options: "i"}
		filter["$or"] = []bson.M{
			{"name": pattern},
			{"college_slug": pattern},
			{"aliases": pattern},
		}
	}

	if strings.TrimSpace(params.Country) != "" && strings.ToLower(params.Country) != "all" {
		filter["country"] = strings.TrimSpace(params.Country)
	}

	if strings.TrimSpace(params.Source) != "" && strings.ToLower(params.Source) != "all" {
		filter["sources"] = strings.TrimSpace(params.Source)
	}

	total, err := config.CollegesRegistryCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("count registry documents: %w", err)
	}

	skip := int64((params.Page - 1) * params.Limit)
	limit := int64(params.Limit)

	findOpts := options.Find().
		SetSkip(skip).
		SetLimit(limit).
		SetSort(bson.D{{Key: "name", Value: 1}})

	cursor, err := config.CollegesRegistryCollection.Find(ctx, filter, findOpts)
	if err != nil {
		return nil, fmt.Errorf("find registry documents: %w", err)
	}
	defer cursor.Close(ctx)

	var colleges []models.CollegeRegistryItem
	if err := cursor.All(ctx, &colleges); err != nil {
		return nil, fmt.Errorf("decode registry items: %w", err)
	}
	if colleges == nil {
		colleges = []models.CollegeRegistryItem{}
	}

	// Normalize status and sections for UI contract compliance (R01)
	for i := range colleges {
		if colleges[i].TotalSections <= 0 {
			colleges[i].TotalSections = 17
		}
		normStatus := strings.ToUpper(strings.TrimSpace(colleges[i].Status))
		if normStatus == "" {
			raw := strings.ToLower(strings.TrimSpace(colleges[i].LastScrapeStatus))
			switch raw {
			case "completed", "success":
				normStatus = "COMPLETED"
			case "running", "in_progress":
				normStatus = "RUNNING"
			case "failed":
				normStatus = "FAILED"
			case "partial":
				normStatus = "PARTIAL"
			case "stopped":
				normStatus = "STOPPED"
			default:
				normStatus = "NOT_STARTED"
			}
		}
		colleges[i].Status = normStatus
		if normStatus == "RUNNING" || colleges[i].LastScrapeStatus == "running" {
			colleges[i].ActiveScraping = true
		}
		if colleges[i].CompletedSections == 0 && normStatus == "COMPLETED" {
			colleges[i].CompletedSections = colleges[i].TotalSections
		}
	}

	// Fetch distinct countries for filter dropdown. A failure here must be reported to the
	// client, otherwise an empty list is indistinguishable from "no countries exist" (R20).
	warnings := []string{}
	countriesComplete := true
	countryValues, distErr := config.CollegesRegistryCollection.Distinct(ctx, "country", bson.M{"country": bson.M{"$ne": ""}})
	countries := make([]string, 0, len(countryValues))
	if distErr != nil {
		countriesComplete = false
		warnings = append(warnings, "The country filter list could not be loaded (query failed), so it may be incomplete and the country filter is unreliable.")
		log.Printf("[RegistryService] Warning: Failed to query distinct countries: %v", distErr)
	} else {
		for _, c := range countryValues {
			if s, ok := c.(string); ok && strings.TrimSpace(s) != "" {
				countries = append(countries, strings.TrimSpace(s))
			}
		}
	}

	// Per-source catalog totals for the dashboard tabs. Omit them entirely on failure so the
	// UI hides the badge rather than displaying a fabricated number (R01/R20).
	counts, countsErr := registrySourceCounts(ctx)
	if countsErr != nil {
		warnings = append(warnings, "Per-source catalog totals could not be loaded, so the source tab counts are hidden.")
		log.Printf("[RegistryService] Warning: Failed to compute registry source counts: %v", countsErr)
	}

	totalPages := int((total + int64(params.Limit) - 1) / int64(params.Limit))

	return &models.RegistryListResponse{
		Total:             total,
		Page:              params.Page,
		Limit:             params.Limit,
		TotalPages:        totalPages,
		TargetYear:        params.TargetYear,
		Countries:         countries,
		CountriesComplete: countriesComplete,
		Counts:            counts,
		Warnings:          warnings,
		Colleges:          colleges,
	}, nil
}

// registrySourceCounts returns the unfiltered catalog totals per source for the admin source tabs.
func registrySourceCounts(ctx context.Context) (*models.RegistryCounts, error) {
	all, err := config.CollegesRegistryCollection.CountDocuments(ctx, bson.M{})
	if err != nil {
		return nil, fmt.Errorf("count all registry documents: %w", err)
	}
	qs, err := config.CollegesRegistryCollection.CountDocuments(ctx, bson.M{"sources": "qs"})
	if err != nil {
		return nil, fmt.Errorf("count qs registry documents: %w", err)
	}
	excel, err := config.CollegesRegistryCollection.CountDocuments(ctx, bson.M{"sources": "excel"})
	if err != nil {
		return nil, fmt.Errorf("count excel registry documents: %w", err)
	}
	return &models.RegistryCounts{All: all, QS: qs, Excel: excel}, nil
}

// CreateCollegeRegistryItem manually adds a new institution into the registry, preventing duplicate slugs.
// It returns ErrInvalidCollegeInput for rejected payloads, ErrDuplicateCollege when the slug already
// exists, and an unwrapped driver error for genuine database failures so the caller can answer 503 (R21).
func CreateCollegeRegistryItem(ctx context.Context, req models.CreateCollegeRegistryRequest) (*models.CollegeRegistryItem, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: college name is required", ErrInvalidCollegeInput)
	}

	country := strings.TrimSpace(req.Country)
	if country == "" {
		country = "Global"
	}

	targetYear := req.TargetYear
	if targetYear <= 0 {
		targetYear = time.Now().UTC().Year() + 1
	}

	slug := GenerateCollegeSlug(name)
	if slug == "" {
		return nil, fmt.Errorf("%w: could not derive valid college slug from name: %s", ErrInvalidCollegeInput, name)
	}

	now := time.Now().UTC()

	// Check if already registered with robust Mongo error discrimination (R21)
	var existing models.CollegeRegistryItem
	err := config.CollegesRegistryCollection.FindOne(ctx, bson.M{"college_slug": slug}).Decode(&existing)
	if err == nil {
		return nil, fmt.Errorf("%w: college with slug '%s' is already registered (existing name: '%s')", ErrDuplicateCollege, slug, existing.Name)
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
		// Real driver/connection failure, not a duplicate.
		return nil, fmt.Errorf("failed to verify college existence in database: %w", err)
	}

	item := models.CollegeRegistryItem{
		CollegeSlug:      slug,
		Name:             name,
		Country:          country,
		Sources:          []string{"manual"},
		Aliases:          []string{name},
		TargetYear:       targetYear,
		LastScrapeStatus: "not_scraped",
		Website:          strings.TrimSpace(req.Website),
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	res, err := config.CollegesRegistryCollection.InsertOne(ctx, item)
	if err != nil {
		// The unique slug index is the real arbiter; a concurrent insert can lose the race above.
		if mongo.IsDuplicateKeyError(err) {
			return nil, fmt.Errorf("%w: college with slug '%s' is already registered", ErrDuplicateCollege, slug)
		}
		return nil, fmt.Errorf("insert college registry item: %w", err)
	}

	if oid, ok := res.InsertedID.(primitive.ObjectID); ok {
		item.ID = oid
	}

	return &item, nil
}

// DeleteCollegeRegistryItem removes an institution from the registry by its slug.
func DeleteCollegeRegistryItem(ctx context.Context, slug string) error {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return fmt.Errorf("college slug is required")
	}

	res, err := config.CollegesRegistryCollection.DeleteOne(ctx, bson.M{"college_slug": slug})
	if err != nil {
		return fmt.Errorf("delete college registry item: %w", err)
	}
	if res.DeletedCount == 0 {
		return fmt.Errorf("college with slug '%s' not found", slug)
	}
	return nil
}

// GetCollegeRegistryItem fetches a single registry record by slug.
func GetCollegeRegistryItem(ctx context.Context, slug string) (*models.CollegeRegistryItem, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, fmt.Errorf("college slug is required")
	}

	var item models.CollegeRegistryItem
	if err := config.CollegesRegistryCollection.FindOne(ctx, bson.M{"college_slug": slug}).Decode(&item); err != nil {
		return nil, err
	}
	return &item, nil
}

// UpdateCollegeRegistryScrapeStatus updates the scrape status and last scraped year for a college.
func UpdateCollegeRegistryScrapeStatus(ctx context.Context, slug, status string, year int) error {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return fmt.Errorf("college slug is required")
	}

	update := bson.M{
		"$set": bson.M{
			"last_scrape_status": status,
			"updated_at":         time.Now().UTC(),
		},
	}
	if year > 0 {
		update["$set"].(bson.M)["last_scraped_year"] = year
	}

	_, err := config.CollegesRegistryCollection.UpdateOne(ctx, bson.M{"college_slug": slug}, update)
	return err
}
