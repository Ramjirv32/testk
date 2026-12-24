package admin

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/utils"

	"github.com/gorilla/mux"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Masters CRUD — generic driver for the Laravel "Masters" section:
// formats, degree types, special programmes, competitive websites, degrees,
// university names, currencies, currency values, currency ranges, countries
// and plan feature limits. Each resource is a small document keyed by name;
// per-resource config below declares the collection and extra fields.

type masterResource struct {
	Collection string
	// ExtraFields copied verbatim from the request body on create/update.
	ExtraFields []string
	// UniqueOn name (case-insensitive). All Laravel masters enforce this.
	NameLabel string
}

var masterResources = map[string]masterResource{
	"formats":              {Collection: "formats", NameLabel: "format"},
	"special-programmes":   {Collection: "special_programmes", NameLabel: "special programme"},
	"competitive-websites": {Collection: "competitive_websites", NameLabel: "competitive website"},
	"degrees":              {Collection: "degrees", NameLabel: "degree"},
	"degree-types":         {Collection: "degree_types", ExtraFields: []string{"discipline_id", "degree_id"}, NameLabel: "degree type"},
	"university-names":     {Collection: "university_names", NameLabel: "university name"},
	"currencies":           {Collection: "currencies", ExtraFields: []string{"symbol", "exchange_rate", "display"}, NameLabel: "currency"},
	"currency-values":      {Collection: "currency_values", ExtraFields: []string{"currency_id"}, NameLabel: "currency value"},
	"currency-ranges":      {Collection: "currency_ranges", ExtraFields: []string{"currency_id", "value_id"}, NameLabel: "currency range"},
	"countries":            {Collection: "countries", NameLabel: "country"},
	"plan-feature-limits":  {Collection: "plan_feature_limits", ExtraFields: []string{"subscription_id", "limit"}, NameLabel: "feature"},
}

func masterColl(resource string) (*masterResource, bool) {
	res, ok := masterResources[resource]
	return &res, ok
}

// NameField is "name" for every resource except plan-feature-limits.
func (m *masterResource) nameField() string {
	if m.Collection == "plan_feature_limits" {
		return "feature_name"
	}
	return "name"
}

func resolveMaster(w http.ResponseWriter, r *http.Request) (*masterResource, bool) {
	resource := mux.Vars(r)["resource"]
	res, ok := masterColl(resource)
	if !ok {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Unknown master resource"})
		return nil, false
	}
	return res, true
}

func coll(name string) *mongo.Collection {
	return config.TruDB.Collection(name)
}

// AdminListMasters — GET /api/admin/masters/{resource}
func AdminListMasters(w http.ResponseWriter, r *http.Request) {
	res, ok := resolveMaster(w, r)
	if !ok {
		return
	}
	p := utils.ParsePageParams(r, 20, 100)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	filter := bson.M{}
	if p.Query != "" {
		filter[res.nameField()] = bson.M{"$regex": regexp.QuoteMeta(p.Query), "$options": "i"}
	}
	total, err := coll(res.Collection).CountDocuments(ctx, filter)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load records"})
		return
	}
	cur, err := coll(res.Collection).Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: res.nameField(), Value: 1}}).
			SetSkip(int64((p.Page-1)*p.Limit)).
			SetLimit(int64(p.Limit)))
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load records"})
		return
	}
	defer cur.Close(ctx)
	rows := make([]bson.M, 0)
	if err := cur.All(ctx, &rows); err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load records"})
		return
	}
	for _, row := range rows {
		normalizeMasterID(row)
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{"data": rows}, total, p))
}

func normalizeMasterID(row bson.M) {
	// Emit a single stable "id" (hex for ObjectIDs) and drop the raw _id so
	// consumers never see both keys.
	if oid, ok := row["_id"].(primitive.ObjectID); ok {
		row["id"] = oid.Hex()
	} else if s, ok := row["_id"].(string); ok {
		row["id"] = s
	}
	delete(row, "_id")
}

func masterBody(r *http.Request) (map[string]interface{}, error) {
	var body map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, err
	}
	return body, nil
}

func masterName(body map[string]interface{}, field string) string {
	if v, ok := body[field].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// AdminCreateMaster — POST /api/admin/masters/{resource}
func AdminCreateMaster(w http.ResponseWriter, r *http.Request) {
	res, ok := resolveMaster(w, r)
	if !ok {
		return
	}
	body, err := masterBody(r)
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	nf := res.nameField()
	name := masterName(body, nf)
	if name == "" && res.Collection != "plan_feature_limits" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("Please enter a %s name", res.NameLabel)})
		return
	}
	if len(name) > 300 {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Name is too long"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	if name != "" {
		dup := bson.M{nf: bson.M{"$regex": "^" + regexp.QuoteMeta(name) + "$", "$options": "i"}}
		// plan feature limits are unique per (subscription, feature)
		if res.Collection == "plan_feature_limits" {
			dup["subscription_id"] = masterName(body, "subscription_id")
		}
		if n, _ := coll(res.Collection).CountDocuments(ctx, dup); n > 0 {
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("A %s with this name already exists", res.NameLabel)})
			return
		}
	}

	doc := bson.M{
		"_id":        primitive.NewObjectID(),
		nf:           name,
		"created_at": time.Now().UTC(),
		"updated_at": time.Now().UTC(),
	}
	copyMasterFields(doc, body, res)
	// status defaults to active for the simple masters
	if _, has := doc["status"]; !has && usesStatus(res) {
		doc["status"] = 1
	}
	if res.Collection == "university_names" {
		if _, has := doc["is_active"]; !has {
			doc["is_active"] = true
		}
	}

	if _, err := coll(res.Collection).InsertOne(ctx, doc); err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save the record"})
		return
	}
	normalizeMasterID(doc)
	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{"data": doc})
}

func usesStatus(res *masterResource) bool {
	switch res.Collection {
	case "university_names", "currencies", "currency_values", "currency_ranges", "plan_feature_limits", "countries":
		return false
	}
	return true
}

// sameNumber compares the loose numeric values the driver returns for a
// float/int field.
func sameNumber(a, b interface{}) bool {
	toFloat := func(v interface{}) (float64, bool) {
		switch n := v.(type) {
		case float64:
			return n, true
		case float32:
			return float64(n), true
		case int:
			return float64(n), true
		case int32:
			return float64(n), true
		case int64:
			return float64(n), true
		}
		return 0, false
	}
	fa, oka := toFloat(a)
	fb, okb := toFloat(b)
	if !oka || !okb {
		return false
	}
	diff := fa - fb
	if diff < 0 {
		diff = -diff
	}
	return diff < 1e-9
}

func copyMasterFields(doc, body bson.M, res *masterResource) {
	for _, f := range res.ExtraFields {
		if v, ok := body[f]; ok {
			doc[f] = v
		}
	}
	if v, ok := body["description"].(string); ok {
		doc["description"] = strings.TrimSpace(v)
	}
	if v, ok := body["status"]; ok {
		doc["status"] = v
	}
	if v, ok := body["is_active"]; ok {
		doc["is_active"] = v
	}
}

// AdminUpdateMaster — PUT /api/admin/masters/{resource}/{id}
func AdminUpdateMaster(w http.ResponseWriter, r *http.Request) {
	res, ok := resolveMaster(w, r)
	if !ok {
		return
	}
	id, err := primitive.ObjectIDFromHex(mux.Vars(r)["id"])
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid record id"})
		return
	}
	body, err := masterBody(r)
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	nf := res.nameField()
	name := masterName(body, nf)
	if name == "" && res.Collection != "plan_feature_limits" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("Please enter a %s name", res.NameLabel)})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	var existing bson.M
	if err := coll(res.Collection).FindOne(ctx, bson.M{"_id": id}).Decode(&existing); err != nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Record not found"})
		return
	}
	if name != "" {
		dup := bson.M{nf: bson.M{"$regex": "^" + regexp.QuoteMeta(name) + "$", "$options": "i"}, "_id": bson.M{"$ne": id}}
		if n, _ := coll(res.Collection).CountDocuments(ctx, dup); n > 0 {
			utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("A %s with this name already exists", res.NameLabel)})
			return
		}
	}

	set := bson.M{"updated_at": time.Now().UTC()}
	if name != "" {
		set[nf] = name
	}
	tmp := bson.M{}
	copyMasterFields(tmp, body, res)
	for k, v := range tmp {
		set[k] = v
	}
	// Only a *changed* exchange rate locks the row: toggling the symbol or
	// the header-selector flag must not freeze the daily rate refresh.
	if res.Collection == "currencies" {
		if incoming, touched := set["exchange_rate"]; touched {
			if !sameNumber(existing["exchange_rate"], incoming) {
				set["rates_locked"] = true
			}
		}
	}

	if _, err := coll(res.Collection).UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set}); err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not update the record"})
		return
	}
	var updated bson.M
	_ = coll(res.Collection).FindOne(ctx, bson.M{"_id": id}).Decode(&updated)
	normalizeMasterID(updated)
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"data": updated})
}

// AdminDeleteMaster — DELETE /api/admin/masters/{resource}/{id}
func AdminDeleteMaster(w http.ResponseWriter, r *http.Request) {
	res, ok := resolveMaster(w, r)
	if !ok {
		return
	}
	id, err := primitive.ObjectIDFromHex(mux.Vars(r)["id"])
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid record id"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	result, err := coll(res.Collection).DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not delete the record"})
		return
	}
	if result.DeletedCount == 0 {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "Record not found"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Deleted"})
}

// AdminImportUniversityNames — POST /api/admin/masters/university-names/import
// Accepts a CSV body (one name per line, optional header row) like the Laravel
// Excel import. Duplicates (case-insensitive) are skipped, not errors.
func AdminImportUniversityNames(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Upload a CSV file"})
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Upload a CSV file"})
		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Could not parse the CSV file"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	c := coll("university_names")
	inserted, skipped := 0, 0
	now := time.Now().UTC()
	for i, rec := range records {
		if len(rec) == 0 {
			continue
		}
		name := strings.TrimSpace(rec[0])
		if name == "" || len(name) > 300 {
			continue
		}
		// skip a header row like "name" / "university name"
		if i == 0 && (strings.EqualFold(name, "name") || strings.Contains(strings.ToLower(name), "university")) {
			continue
		}
		dup := bson.M{"name": bson.M{"$regex": "^" + regexp.QuoteMeta(name) + "$", "$options": "i"}}
		if n, _ := c.CountDocuments(ctx, dup); n > 0 {
			skipped++
			continue
		}
		if _, err := c.InsertOne(ctx, bson.M{
			"_id": primitive.NewObjectID(), "name": name, "is_active": true,
			"created_at": now, "updated_at": now,
		}); err == nil {
			inserted++
		}
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"inserted": inserted, "skipped_duplicates": skipped,
		"message": fmt.Sprintf("Imported %d university names (%d duplicates skipped)", inserted, skipped),
	})
}

// csvSafe neutralises spreadsheet formula injection: a master name like
// "=HYPERLINK(...)" must be treated as text, not executed when an admin opens
// the exported CSV in Excel/Sheets.
func csvSafe(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

// AdminExportMasters — GET /api/admin/masters/{resource}/export
func AdminExportMasters(w http.ResponseWriter, r *http.Request) {
	res, ok := resolveMaster(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	cur, err := coll(res.Collection).Find(ctx, bson.M{},
		options.Find().SetSort(bson.D{{Key: res.nameField(), Value: 1}}))
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not export records"})
		return
	}
	defer cur.Close(ctx)

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s.csv", res.Collection))
	writer := csv.NewWriter(w)
	nf := res.nameField()
	headers := append([]string{nf}, res.ExtraFields...)
	headers = append(headers, "description")
	_ = writer.Write(headers)
	for cur.Next(ctx) {
		var row bson.M
		if cur.Decode(&row) != nil {
			continue
		}
		line := make([]string, 0, len(headers))
		for _, h := range headers {
			if row[h] == nil {
				line = append(line, "")
			} else {
				line = append(line, csvSafe(fmt.Sprintf("%v", row[h])))
			}
		}
		_ = writer.Write(line)
	}
	writer.Flush()
}
