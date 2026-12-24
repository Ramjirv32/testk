package qsranking

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type rankingFile struct {
	// Year is written by the scraper. The import must store rows under the
	// edition the run produced (current+1 / schedule), never under whatever
	// "current" happens to be when the import executes.
	Year         int                 `json:"year"`
	Dataset      string              `json:"dataset"`
	Universities []rankingUniversity `json:"universities"`
}

type rankingUniversity struct {
	Rank        string              `json:"rank"`
	Score       string              `json:"score"`
	Name        string              `json:"name"`
	InnerURL    string              `json:"inner_url"`
	Location    string              `json:"location"`
	LogoURL     string              `json:"logo_url"`
	LogoPath    string              `json:"logo_path"`
	Links       []map[string]string `json:"links"`
	RawText     string              `json:"raw_text"`
	SourcePages []int               `json:"source_pages"`
}

var firstNumber = regexp.MustCompile(`\d+`)

func ImportDefaultRankings(ctx context.Context) (int, error) {
	moduleDir, err := FindQSModuleDir()
	if err != nil {
		return 0, err
	}
	path := latestQSArtifactPath(moduleDir, "qs-qsranking.json")
	if path == "" {
		// Fresh container: the artifact may only exist in object storage.
		if stored, _, err := LatestQSArtifactFromStorage(ctx, "qs-qsranking.json"); err == nil {
			path = stored
		}
	}
	if path == "" {
		return 0, fmt.Errorf("no qs-qsranking.json artifact found under %s/<year>/", moduleDir)
	}
	return ImportRankingsFile(ctx, path)
}

func ImportRankingsFile(ctx context.Context, path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("read QS rankings JSON: %w", err)
	}
	var payload rankingFile
	if err := json.Unmarshal(data, &payload); err != nil {
		return 0, fmt.Errorf("parse QS rankings JSON: %w", err)
	}

	now := time.Now().UTC()
	edition := payload.Year
	if edition < 2000 {
		edition = currentQSEdition(now)
	}
	models := make([]mongo.WriteModel, 0, len(payload.Universities))
	for _, university := range payload.Universities {
		university.Rank = strings.TrimSpace(university.Rank)
		university.Name = strings.TrimSpace(university.Name)
		if university.Rank == "" || university.Name == "" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(university.InnerURL))
		if key == "" {
			key = strings.ToLower(strings.Join(strings.Fields(university.Name), " "))
		}
		document := bson.M{
			"ranking_year": edition,
			"key":          key,
			"rank":         university.Rank,
			"rank_order":   rankOrder(university.Rank),
			"score":        strings.TrimSpace(university.Score),
			"score_number": scoreNumber(university.Score),
			"name":         university.Name,
			"inner_url":    strings.TrimSpace(university.InnerURL),
			"location":     strings.TrimSpace(university.Location),
			"country":      countryFromLocation(university.Location),
			"logo_url":     strings.TrimSpace(university.LogoURL),
			"logo_path":    normalizeLogoPath(university.LogoPath),
			"links":        university.Links,
			"raw_text":     university.RawText,
			"source_pages": university.SourcePages,
			"source":       "QS",
			"updated_at":   now,
		}
		models = append(models, mongo.NewUpdateOneModel().
			SetFilter(bson.M{"ranking_year": edition, "key": key}).
			SetUpdate(bson.M{"$set": document, "$setOnInsert": bson.M{"created_at": now}}).
			SetUpsert(true))
	}
	if len(models) == 0 {
		return 0, fmt.Errorf("QS rankings JSON contains no ranked universities")
	}

	index := mongo.IndexModel{
		Keys:    bson.D{{Key: "ranking_year", Value: 1}, {Key: "key", Value: 1}},
		Options: options.Index().SetUnique(true),
	}
	if _, err := config.QSRankingsCollection.Indexes().CreateOne(ctx, index); err != nil {
		return 0, fmt.Errorf("create QS rankings index: %w", err)
	}
	if _, err := config.QSRankingsCollection.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false)); err != nil {
		return 0, fmt.Errorf("upsert QS rankings into MongoDB: %w", err)
	}

	_, _ = config.TruDB.Collection("qs_rankings_meta").UpdateOne(
		ctx,
		bson.M{"_id": "latest"},
		bson.M{"$set": bson.M{
			"ranking_year":   edition,
			"imported_count": len(models),
			"source_file":    path,
			"updated_at":     now,
		}},
		options.Update().SetUpsert(true),
	)
	InvalidateRankingListCache(ctx)
	return len(models), nil
}

// normalizeLogoPath rewrites the retired "/api/qs-assets/" prefix to the
// static folder the University frontend actually serves. Older QS exports
// still carry the dead prefix, so imported documents must be normalised.
func normalizeLogoPath(value string) string {
	value = strings.TrimSpace(value)
	if rest, found := strings.CutPrefix(value, "/api/qs-assets/"); found {
		return "/images/qs-universities/" + rest
	}
	return value
}

func scoreNumber(score string) float64 {
	value, _ := strconv.ParseFloat(strings.TrimSpace(score), 64)
	return value
}

func currentQSEdition(now time.Time) int {
	if now.Month() >= time.June {
		return now.Year() + 1
	}
	return now.Year()
}

func rankOrder(rank string) int {
	match := firstNumber.FindString(rank)
	if match == "" {
		return 999999
	}
	value, err := strconv.Atoi(match)
	if err != nil {
		return 999999
	}
	return value
}

// campusSuffixPattern matches the "+N" counter QS appends when a university
// lists extra campuses, e.g. "United States +1".
var campusSuffixPattern = regexp.MustCompile(`\s+\+\d+$`)

func countryFromLocation(location string) string {
	parts := strings.Split(location, ",")
	// Walk backwards: some rows end with an empty segment such as "City, ".
	for index := len(parts) - 1; index >= 0; index-- {
		country := strings.TrimSpace(parts[index])
		if country == "" {
			continue
		}
		return strings.TrimSpace(campusSuffixPattern.ReplaceAllString(country, ""))
	}
	return ""
}

// NormalizeRankingRow fills the derived fields the public list and filters
// rely on. Admin JSON imports used to copy raw rows verbatim, which left
// rank_order=0 (name-sorted lists), inner_url empty (dead links) and country
// blank (empty country filter).
func NormalizeRankingRow(row bson.M, name string, year int) {
	name = strings.TrimSpace(name)
	row["name"] = name
	row["ranking_year"] = year

	inner, _ := row["inner_url"].(string)
	if strings.TrimSpace(inner) == "" {
		if u, ok := row["url"].(string); ok {
			inner = u
		}
	}
	inner = strings.TrimSpace(inner)
	row["inner_url"] = inner

	logo, _ := row["logo_url"].(string)
	if strings.TrimSpace(logo) == "" {
		if l, ok := row["logo"].(string); ok {
			logo = l
		}
	}
	row["logo_url"] = strings.TrimSpace(logo)

	key := strings.ToLower(inner)
	if key == "" {
		key = strings.ToLower(strings.Join(strings.Fields(name), " "))
	}
	row["key"] = key

	rank := strings.TrimSpace(fmt.Sprint(row["rank"]))
	row["rank"] = rank
	if _, ok := row["rank_order"]; !ok || fmt.Sprint(row["rank_order"]) == "0" || fmt.Sprint(row["rank_order"]) == "<nil>" {
		row["rank_order"] = rankOrder(rank)
	}
	score := strings.TrimSpace(fmt.Sprint(row["score"]))
	if score == "<nil>" {
		score = ""
	}
	row["score"] = score
	if _, ok := row["score_number"]; !ok || fmt.Sprint(row["score_number"]) == "0" {
		row["score_number"] = scoreNumber(score)
	}
	if c, _ := row["country"].(string); strings.TrimSpace(c) == "" {
		loc, _ := row["location"].(string)
		row["country"] = countryFromLocation(loc)
	}
	row["tied"] = strings.HasPrefix(rank, "=")
	row["is_qs_ranked"] = regexp.MustCompile(`\d`).MatchString(rank)
	if _, ok := row["source"]; !ok {
		row["source"] = "QS"
	}
}
