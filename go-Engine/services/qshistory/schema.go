package qshistory

import "time"

// RankingEditionRecord represents an immutable QS ranking entry for a specific edition.
type RankingEditionRecord struct {
	EditionYear     int       `bson:"edition_year" json:"edition_year"`
	RankingType     string    `bson:"ranking_type" json:"ranking_type"` // world, subject, region, sustainability
	SubjectOrRegion string    `bson:"subject_or_region" json:"subject_or_region"`
	InstitutionID   string    `bson:"institution_id" json:"institution_id"`
	InstitutionName string    `bson:"institution_name" json:"institution_name"`
	Country         string    `bson:"country" json:"country"`
	City            string    `bson:"city" json:"city"`
	RankDisplay     string    `bson:"rank_display" json:"rank_display"`
	RankNumeric     int       `bson:"rank_numeric" json:"rank_numeric"`
	Tied            bool      `bson:"tied" json:"tied"`
	IsBand          bool      `bson:"is_band" json:"is_band"`
	Published       bool      `bson:"published" json:"published"`
	PublishedAt     time.Time `bson:"published_at" json:"published_at"`
	Source          string    `bson:"source" json:"source"`
}
