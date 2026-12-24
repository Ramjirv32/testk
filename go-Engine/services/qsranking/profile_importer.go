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
	"gobackend/services/storage"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func ImportDefaultProfiles(ctx context.Context) (int, error) {
	moduleDir, err := FindQSModuleDir()
	if err != nil {
		return 0, err
	}
	directory := filepath.Join(moduleDir, "profiles")
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) && storage.Enabled() {
		// Fresh container: profiles exist only in object storage.
		keys, listErr := storage.List(ctx, "qs/profiles/")
		if listErr == nil && len(keys) > 0 {
			tmp := filepath.Join(os.TempDir(), "qs-profiles")
			_ = os.MkdirAll(tmp, 0o755)
			for _, key := range keys {
				name := filepath.Base(key)
				if !strings.HasSuffix(name, ".json") {
					continue
				}
				_ = storage.DownloadToFile(ctx, key, filepath.Join(tmp, name))
			}
			directory = tmp
			entries, err = os.ReadDir(directory)
		}
	}
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read QS profiles directory: %w", err)
	}

	now := time.Now().UTC()
	profileWrites := make([]mongo.WriteModel, 0, len(entries))
	rankingWrites := make([]mongo.WriteModel, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			continue
		}
		var profile bson.M
		if json.Unmarshal(data, &profile) != nil {
			continue
		}
		name := strings.TrimSpace(fmt.Sprint(profile["college_name"]))
		if name == "" || name == "<nil>" {
			continue
		}
		key := strings.ToLower(strings.Join(strings.Fields(name), " "))
		profile["key"] = key
		profile["updated_at"] = now
		// Persist the edition the profile belongs to so freshness checks stop
		// depending on the calendar year of scraped_at.
		if _, exists := profile["ranking_year"]; !exists {
			profile["ranking_year"] = latestRankingYear(ctx)
		}
		profileWrites = append(profileWrites, mongo.NewUpdateOneModel().
			SetFilter(bson.M{"key": key}).
			SetUpdate(bson.M{"$set": profile, "$setOnInsert": bson.M{"created_at": now}}).
			SetUpsert(true))

		set := bson.M{"profile_available": true, "profile_updated_at": now}
		if filters, ok := profile["filters"].(map[string]interface{}); ok {
			for _, field := range []string{"disciplines", "university_type", "formats", "degrees", "special_programs"} {
				if value, exists := filters[field]; exists {
					set[field] = value
				}
			}
		} else if filters, ok := profile["filters"].(bson.M); ok {
			for field, value := range filters {
				set[field] = value
			}
		}
		rankingWrites = append(rankingWrites, mongo.NewUpdateOneModel().
			SetFilter(bson.M{"$or": bson.A{bson.M{"key": key}, bson.M{"name": name}}}).
			SetUpdate(bson.M{"$set": set}))
	}
	if len(profileWrites) == 0 {
		return 0, nil
	}
	if _, err := config.QSUniversityProfilesCollection.BulkWrite(ctx, profileWrites, options.BulkWrite().SetOrdered(false)); err != nil {
		return 0, fmt.Errorf("upsert QS profiles: %w", err)
	}
	if len(rankingWrites) > 0 {
		_, _ = config.QSRankingsCollection.BulkWrite(ctx, rankingWrites, options.BulkWrite().SetOrdered(false))
	}
	InvalidateRankingListCache(ctx)
	return len(profileWrites), nil
}
