package collegesvc

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// SectionHistoryItem is one immutable yearly snapshot stored by the
// course-search pipeline.
type SectionHistoryItem struct {
	Year           int                    `json:"year"`
	Section        string                 `json:"section"`
	Status         string                 `json:"status"`
	UpdatedForYear int                    `json:"updated_for_year"`
	DataYear       int                    `json:"data_year"`
	ObjectKey      string                 `json:"object_key,omitempty"`
	VerifiedAt     time.Time              `json:"verified_at,omitempty"`
	Data           map[string]interface{} `json:"data"`
}

var catalogHistorySections = map[string]bool{
	"ug": true, "pg": true, "phd": true, "scholarships": true, "departments": true,
}

func normalizeHistorySection(section string) string {
	switch strings.ToLower(strings.TrimSpace(section)) {
	case "statistics", "student_stats", "student_statistics":
		return "student_statistics"
	case "ranking", "rankings":
		return "rankings"
	case "fee", "fees":
		return "fees"
	case "placement", "placements":
		return "placements"
	case "scholarship", "scholarships":
		return "scholarships"
	case "department", "departments":
		return "departments"
	case "admission", "admissions":
		return "admissions"
	case "campus":
		return "campus"
	case "overview":
		return "overview"
	case "ug", "pg", "phd":
		return strings.ToLower(strings.TrimSpace(section))
	}
	return strings.ToLower(strings.TrimSpace(section))
}

// GetSectionHistory returns the newest N years for one college section (or all
// sections when section is empty). Catalog sections are read from
// catalog_section_history; the other seven stay in college_section_history.
func GetSectionHistory(collegeName, country, section string, depth int) (map[string]interface{}, error) {
	if depth <= 0 {
		depth = 3
	}
	if depth > 6 {
		depth = 6
	}
	collegeName = strings.TrimSpace(collegeName)
	country = strings.TrimSpace(country)
	if collegeName == "" {
		return nil, nil
	}
	section = normalizeHistorySection(section)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	filter := bson.M{
		"college_name": bson.M{"$regex": "^" + regexp.QuoteMeta(collegeName) + "$", "$options": "i"},
	}
	if country != "" {
		filter["country"] = bson.M{"$regex": "^" + regexp.QuoteMeta(country) + "$", "$options": "i"}
	}
	if section != "" {
		filter["section"] = section
	}

	collections := make([]*mongo.Collection, 0, 2)
	if section == "" || !catalogHistorySections[section] {
		if config.CollegeSectionHistoryCollection != nil {
			collections = append(collections, config.CollegeSectionHistoryCollection)
		}
	}
	if section == "" || catalogHistorySections[section] {
		if config.CatalogSectionHistoryCollection != nil {
			collections = append(collections, config.CatalogSectionHistoryCollection)
		}
	}
	if len(collections) == 0 && config.CollegeSectionHistoryCollection != nil {
		collections = append(collections, config.CollegeSectionHistoryCollection)
	}

	limit := int64(depth)
	if section == "" {
		limit = int64(depth * 12)
	}

	items := make([]SectionHistoryItem, 0)
	for _, coll := range collections {
		cur, err := coll.Find(ctx, filter,
			options.Find().SetSort(bson.D{{Key: "year", Value: -1}}).SetLimit(limit))
		if err != nil {
			return nil, err
		}
		for cur.Next(ctx) {
			var doc struct {
				Year           int                    `bson:"year"`
				Section        string                 `bson:"section"`
				Status         string                 `bson:"status"`
				UpdatedForYear int                    `bson:"updated_for_year"`
				DataYear       int                    `bson:"data_year"`
				ObjectKey      string                 `bson:"object_key"`
				VerifiedAt     time.Time              `bson:"verified_at"`
				Data           map[string]interface{} `bson:"data"`
			}
			if err := cur.Decode(&doc); err != nil {
				continue
			}
			if section == "" && doc.Section != "" && config.CatalogSectionHistoryCollection != nil {
				if catalogHistorySections[doc.Section] && coll == config.CollegeSectionHistoryCollection {
					continue // canonical catalog rows live in catalog_section_history
				}
			}
			items = append(items, SectionHistoryItem{
				Year:           doc.Year,
				Section:        doc.Section,
				Status:         doc.Status,
				UpdatedForYear: doc.UpdatedForYear,
				DataYear:       doc.DataYear,
				ObjectKey:      doc.ObjectKey,
				VerifiedAt:     doc.VerifiedAt,
				Data:           doc.Data,
			})
		}
		err = cur.Err()
		_ = cur.Close(ctx)
		if err != nil {
			return nil, err
		}
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Year != items[j].Year {
			return items[i].Year > items[j].Year
		}
		return items[i].Section < items[j].Section
	})
	if len(items) > int(limit) {
		items = items[:limit]
	}
	years := make([]int, 0)
	seenYears := make(map[int]bool)
	for _, item := range items {
		if !seenYears[item.Year] {
			seenYears[item.Year] = true
			years = append(years, item.Year)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(years)))

	return map[string]interface{}{
		"college_name":    collegeName,
		"country":         country,
		"section":         section,
		"depth":           depth,
		"available_years": years,
		"items":           items,
	}, nil
}
