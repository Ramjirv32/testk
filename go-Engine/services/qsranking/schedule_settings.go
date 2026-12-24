package qsranking

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// QSScheduleSettings controls which edition a scrape writes into.
//
//	source_year   – folder used before the switch date (current edition)
//	target_year   – folder used on/after the switch date (next edition)
//	rescrape_date – the yearly switch date, e.g. "2028-07-20"
//	enabled       – when false the scraper always writes source_year
type QSScheduleSettings struct {
	RescrapeEnabled bool      `json:"rescrape_enabled" bson:"rescrape_enabled"`
	RescrapeDate    string    `json:"rescrape_date" bson:"rescrape_date"`
	SourceYear      int       `json:"source_year" bson:"source_year"`
	TargetYear      int       `json:"target_year" bson:"target_year"`
	UpdatedAt       time.Time `json:"updated_at,omitempty" bson:"updated_at,omitempty"`
}

const scheduleSettingsID = "default"

func DefaultScheduleSettings(now time.Time) QSScheduleSettings {
	// The edition that starts this calendar year is currentYear+1; the switch
	// to the following edition happens on the 20th of July.
	source := now.Year() + 1
	date := time.Date(now.Year(), time.July, 20, 0, 0, 0, 0, time.UTC)
	if now.After(date) {
		date = time.Date(now.Year()+1, time.July, 20, 0, 0, 0, 0, time.UTC)
	}
	return QSScheduleSettings{
		RescrapeEnabled: true,
		RescrapeDate:    date.Format("2006-01-02"),
		SourceYear:      source,
		TargetYear:      source + 1,
	}
}

// ScrapeYear returns the edition a run writes into right now.
func (s QSScheduleSettings) ScrapeYear(now time.Time) int {
	if s.RescrapeEnabled {
		if d, err := time.Parse("2006-01-02", strings.TrimSpace(s.RescrapeDate)); err == nil {
			if !now.UTC().Before(d) {
				return s.TargetYear
			}
		}
	}
	return s.SourceYear
}

func LoadScheduleSettings(ctx context.Context) (QSScheduleSettings, error) {
	var doc QSScheduleSettings
	err := config.TruDB.Collection("qs_schedule_settings").
		FindOne(ctx, bson.M{"_id": scheduleSettingsID}).Decode(&doc)
	def := DefaultScheduleSettings(time.Now().UTC())
	if err != nil {
		return def, nil
	}
	// The years are derived from the calendar, never typed: the edition that
	// starts this year is currentYear+1 and the next one is +1 again.
	doc.SourceYear = def.SourceYear
	doc.TargetYear = def.TargetYear
	if strings.TrimSpace(doc.RescrapeDate) == "" {
		doc.RescrapeDate = def.RescrapeDate
	}
	return doc, nil
}

func SaveScheduleSettings(ctx context.Context, in QSScheduleSettings) (QSScheduleSettings, error) {
	// Ignore any client-supplied years; they are always recalculated.
	def := DefaultScheduleSettings(time.Now().UTC())
	in.SourceYear = def.SourceYear
	in.TargetYear = def.TargetYear
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(in.RescrapeDate)); err != nil {
		return in, fmt.Errorf("rescrape_date must be YYYY-MM-DD")
	}
	in.UpdatedAt = time.Now().UTC()
	_, err := config.TruDB.Collection("qs_schedule_settings").UpdateOne(ctx,
		bson.M{"_id": scheduleSettingsID},
		bson.M{"$set": in},
		options.Update().SetUpsert(true))
	return in, err
}

// WriteUpdateMeta writes the same contract the standalone QS scraper reads
// (update_meta.json) into the module directory and its repo root, so a run
// launched from the admin panel honours the saved schedule.
func WriteUpdateMeta(moduleDir string, s QSScheduleSettings) error {
	startDate := strings.TrimSpace(s.RescrapeDate)
	if !s.RescrapeEnabled {
		// Never active → the scraper always uses source_year.
		startDate = "9999-12-31"
	}
	payload := map[string]interface{}{
		"update_start_date": startDate,
		"source_year":       s.SourceYear,
		"target_year":       s.TargetYear,
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	paths := []string{filepath.Join(moduleDir, "update_meta.json")}
	root := filepath.Dir(moduleDir)
	rootMeta := filepath.Join(root, "update_meta.json")
	if rootMeta != paths[0] {
		paths = append(paths, rootMeta)
	}
	for _, path := range paths {
		if err := os.WriteFile(path, raw, 0644); err != nil {
			return err
		}
	}
	return nil
}
