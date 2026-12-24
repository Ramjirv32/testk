package qsranking

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gobackend/config"
	qsrankingsvc "gobackend/services/qsranking"
	"gobackend/services/rag"
	"gobackend/services/storage"
	"gobackend/utils"

	"github.com/gorilla/mux"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Admin QS-ranking data endpoints.
//
// The public list is a projection meant for cards; the admin table edits the
// whole document, so these handlers return and accept every field verbatim.

// AdminRankingYears — GET /api/admin/qs-rankings/years
func AdminRankingYears(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	rows, err := config.QSRankingsCollection.Aggregate(ctx, bson.A{
		bson.M{"$group": bson.M{"_id": "$ranking_year", "count": bson.M{"$sum": 1}}},
		bson.M{"$sort": bson.M{"_id": 1}},
	})
	if err != nil {
		utils.RespondInternalError(w, "qsranking years", err)
		return
	}
	defer rows.Close(ctx)

	out := make([]bson.M, 0)
	for rows.Next(ctx) {
		var row bson.M
		if rows.Decode(&row) == nil {
			out = append(out, bson.M{"year": row["_id"], "count": row["count"]})
		}
	}
	utils.RespondJSON(w, http.StatusOK, bson.M{"years": out})
}

// AdminRankingList — GET /api/admin/qs-rankings/data?year=&page=&limit=&search=
func AdminRankingList(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	year, _ := strconv.Atoi(q.Get("year"))

	filter := bson.M{}
	if year > 0 {
		filter["ranking_year"] = year
	}
	if search := strings.TrimSpace(q.Get("search")); search != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(search), "$options": "i"}
		filter["$or"] = []bson.M{{"name": rx}, {"country": rx}, {"location": rx}, {"rank": rx}}
	}

	total, err := config.QSRankingsCollection.CountDocuments(ctx, filter)
	if err != nil {
		utils.RespondInternalError(w, "qsranking list count", err)
		return
	}
	cur, err := config.QSRankingsCollection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "rank_order", Value: 1}, {Key: "name", Value: 1}}).
			SetSkip(int64((page-1)*limit)).
			SetLimit(int64(limit)))
	if err != nil {
		utils.RespondInternalError(w, "qsranking list", err)
		return
	}
	defer cur.Close(ctx)

	rows := make([]bson.M, 0, limit)
	for cur.Next(ctx) {
		var doc bson.M
		if cur.Decode(&doc) == nil {
			if oid, ok := doc["_id"].(primitive.ObjectID); ok {
				doc["id"] = oid.Hex()
			} else if s, ok := doc["_id"].(string); ok {
				doc["id"] = s
			}
			delete(doc, "_id")
			rows = append(rows, doc)
		}
	}

	pages := int((total + int64(limit) - 1) / int64(limit))
	utils.RespondJSON(w, http.StatusOK, bson.M{
		"rows": rows, "total": total, "page": page, "limit": limit, "pages": pages,
	})
}

func adminDocID(id string) (interface{}, bool) {
	if oid, err := primitive.ObjectIDFromHex(id); err == nil {
		return oid, true
	}
	if strings.TrimSpace(id) != "" {
		return id, true
	}
	return nil, false
}

// AdminRankingCreate — POST /api/admin/qs-rankings/data
func AdminRankingCreate(w http.ResponseWriter, r *http.Request) {
	var body bson.M
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "The record is not valid JSON.")
		return
	}
	delete(body, "_id")
	delete(body, "id")
	name := strings.TrimSpace(asString(body["name"]))
	year := 0
	switch y := body["ranking_year"].(type) {
	case float64:
		year = int(y)
	case int:
		year = y
	case string:
		year, _ = strconv.Atoi(strings.TrimSpace(y))
	}
	if name == "" || year < 2000 {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "name and ranking_year (>=2000) are required.")
		return
	}
	body["name"] = name
	body["ranking_year"] = year
	if key := strings.TrimSpace(asString(body["key"])); key == "" {
		body["key"] = firstNonEmpty(asString(body["inner_url"]), name)
	}
	now := time.Now().UTC()
	body["created_at"] = now
	body["updated_at"] = now

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res, err := config.QSRankingsCollection.InsertOne(ctx, body)
	if err != nil {
		utils.RespondJSON(w, http.StatusConflict, bson.M{"error": "Could not insert: " + err.Error()})
		return
	}
	qsrankingsvc.InvalidateRankingListCache(r.Context())
	utils.RespondJSON(w, http.StatusCreated, bson.M{"message": "Record created.", "id": res.InsertedID})
}

// AdminRankingUpdate — PUT /api/admin/qs-rankings/data/{id}
func AdminRankingUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := adminDocID(mux.Vars(r)["id"])
	if !ok {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Invalid record id.")
		return
	}
	var body bson.M
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "The record is not valid JSON.")
		return
	}
	delete(body, "_id")
	delete(body, "id")
	if name, ok := body["name"]; ok {
		body["name"] = strings.TrimSpace(asString(name))
	}
	if y, ok := body["ranking_year"].(float64); ok {
		body["ranking_year"] = int(y)
	}
	body["updated_at"] = time.Now().UTC()

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res, err := config.QSRankingsCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": body})
	if err != nil {
		utils.RespondInternalError(w, "qsranking update", err)
		return
	}
	if res.MatchedCount == 0 {
		utils.RespondJSON(w, http.StatusNotFound, bson.M{"error": "Record not found."})
		return
	}
	qsrankingsvc.InvalidateRankingListCache(r.Context())
	utils.RespondJSON(w, http.StatusOK, bson.M{"message": "Record updated."})
}

// AdminRankingDelete — DELETE /api/admin/qs-rankings/data/{id}
func AdminRankingDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := adminDocID(mux.Vars(r)["id"])
	if !ok {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Invalid record id.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res, err := config.QSRankingsCollection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		utils.RespondInternalError(w, "qsranking delete", err)
		return
	}
	if res.DeletedCount == 0 {
		utils.RespondJSON(w, http.StatusNotFound, bson.M{"error": "Record not found."})
		return
	}
	qsrankingsvc.InvalidateRankingListCache(r.Context())
	utils.RespondJSON(w, http.StatusOK, bson.M{"message": "Record deleted."})
}

// AdminRankingImport — POST /api/admin/qs-rankings/data/import
//
// Accepts either {"year":2027,"universities":[...]} (the scraper artifact) or
// a bare array. Every field in each row is stored verbatim; rows are upserted
// on (ranking_year, key) so a re-run replaces the same edition.
func AdminRankingImport(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Year         int              `json:"year"`
		Dataset      string           `json:"dataset"`
		Universities []map[string]any `json:"universities"`
	}
	raw, err := readAll(r)
	if err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Could not read the request body.")
		return
	}
	// Bare array fallback.
	trimmed := strings.TrimSpace(string(raw))
	var rows []map[string]any
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(raw, &rows); err != nil {
			utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "The JSON array is invalid.")
			return
		}
	} else {
		if err := json.Unmarshal(raw, &payload); err != nil {
			utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "The JSON is invalid.")
			return
		}
		rows = payload.Universities
	}
	if len(rows) == 0 {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "No universities in the payload.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	now := time.Now().UTC()
	inserted, updated, skipped := 0, 0, 0
	for _, row := range rows {
		year := payload.Year
		if v, ok := row["ranking_year"]; ok {
			if f, ok := v.(float64); ok {
				year = int(f)
			}
		}
		if year <= 0 {
			if v, ok := row["year"]; ok {
				if f, ok := v.(float64); ok {
					year = int(f)
				}
			}
		}
		name := strings.TrimSpace(asString(row["name"]))
		if year < 2000 || name == "" {
			skipped++
			continue
		}
		set := bson.M{}
		for k, v := range row {
			if k == "_id" || k == "id" {
				continue
			}
			set[k] = v
		}
		qsrankingsvc.NormalizeRankingRow(set, name, year)
		set["updated_at"] = now

		innerURL := strings.TrimSpace(asString(set["inner_url"]))
		key := strings.TrimSpace(asString(set["key"]))
		// Rows without a profile URL are directory-shaped. They must update the
		// existing ranking row by name, even when their own key is a name slug,
		// otherwise every import adds a second, poorer copy.
		match := bson.M{"ranking_year": year, "key": key}
		if innerURL == "" {
			key = strings.ToLower(strings.Join(strings.Fields(name), " "))
			match = bson.M{"ranking_year": year, "name": name}
			set["key"] = key
		}
		res, err := config.QSRankingsCollection.UpdateOne(ctx,
			match,
			bson.M{"$set": set, "$setOnInsert": bson.M{"created_at": now}},
			options.Update().SetUpsert(true))
		if err != nil {
			skipped++
			continue
		}
		if res.UpsertedCount > 0 {
			inserted++
		} else {
			updated++
		}
	}

	// Manual imports are first-class artifacts too: keep the archived JSON in
	// object storage and move the "latest" pointer forward without ever moving
	// it backwards (importing an old year must not change the default).
	if payload.Year >= 2000 {
		metaCtx, metaCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = config.TruDB.Collection("qs_rankings_meta").UpdateOne(metaCtx,
			bson.M{"_id": "latest"},
			bson.M{"$max": bson.M{"ranking_year": payload.Year}, "$set": bson.M{"updated_at": now}},
			options.Update().SetUpsert(true))
		metaCancel()
		if storage.Enabled() {
			storeCtx, storeCancel := context.WithTimeout(context.Background(), 30*time.Second)
			key := fmt.Sprintf("qs/%d/qs-qsranking.json", payload.Year)
			if err := storage.PutBytes(storeCtx, key, raw, "application/json"); err != nil {
				log.Printf(" QS import mirror failed (%s): %v", key, err)
			}
			storeCancel()
		}
		// The RAG payload carries the current edition's rank; rebuild it now
		// instead of waiting for the five-minute worker tick.
		go func() {
			syncCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			if _, err := rag.RunSyncNow(syncCtx); err != nil {
				log.Printf(" RAG sync after QS import failed: %v", err)
			}
		}()
	}

	qsrankingsvc.InvalidateRankingListCache(r.Context())
	utils.RespondJSON(w, http.StatusOK, bson.M{
		"message": "Import finished.", "year": payload.Year,
		"inserted": inserted, "updated": updated, "skipped": skipped, "rows": len(rows),
	})
}

func readAll(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, 64<<20))
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// SortYearsAsc exposes a small helper for tests/other handlers.
func SortYearsAsc(years []int) []int {
	sort.Ints(years)
	return years
}
