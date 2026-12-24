package college

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type collegeSuggestion struct {
	Name    string `json:"name"`
	Country string `json:"country"`
	Type    string `json:"type"`
}

// SearchColleges — GET /api/colleges/search?q=harvard&limit=15
// Lightweight autocomplete for the comparison tool and any future picker.
func SearchColleges(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 {
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"colleges": []collegeSuggestion{}})
		return
	}
	limit := int64(15)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	filter := bson.M{
		"college_name":    bson.M{"$regex": regexp.QuoteMeta(q), "$options": "i"},
		"approval_status": "approved",
	}
	cur, err := config.CollegeCollection.Find(ctx, filter,
		options.Find().
			SetProjection(bson.M{"college_name": 1, "country": 1, "institution_type": 1}).
			SetSort(bson.D{{Key: "college_name", Value: 1}}).
			SetLimit(limit))
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Search unavailable"})
		return
	}
	defer cur.Close(ctx)

	out := make([]collegeSuggestion, 0)
	for cur.Next(ctx) {
		var doc struct {
			Name    string `bson:"college_name"`
			Country string `bson:"country"`
			Type    string `bson:"institution_type"`
		}
		if cur.Decode(&doc) == nil && doc.Name != "" {
			out = append(out, collegeSuggestion{Name: doc.Name, Country: doc.Country, Type: doc.Type})
		}
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"colleges": out})
}

type compareRow struct {
	Name        string `json:"name"`
	Country     string `json:"country,omitempty"`
	Type        string `json:"type,omitempty"`
	Established string `json:"established,omitempty"`
	Campus      string `json:"campus,omitempty"`
	Website     string `json:"website,omitempty"`
	QS          string `json:"qs,omitempty"`
	THE         string `json:"the,omitempty"`
	ARWU        string `json:"arwu,omitempty"`
	National    string `json:"national,omitempty"`
	Tuition     string `json:"tuition,omitempty"`
	UGPrograms  int    `json:"ug_programs"`
	PGPrograms  int    `json:"pg_programs"`
}

// CompareColleges — GET /api/compare?names=A|B|C (pipe or comma separated)
func CompareColleges(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("names")
	raw = strings.ReplaceAll(raw, "|", ",")
	names := make([]string, 0, 4)
	for _, n := range strings.Split(raw, ",") {
		n = strings.TrimSpace(n)
		if n != "" && len(names) < 4 {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"colleges": []compareRow{}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	out := make([]compareRow, 0, len(names))
	for _, name := range names {
		var doc bson.M
		err := config.CollegeCollection.FindOne(ctx,
			bson.M{
				"college_name":    bson.M{"$regex": "^" + regexp.QuoteMeta(name) + "$", "$options": "i"},
				"approval_status": "approved",
			},
		).Decode(&doc)
		if err != nil {
			continue
		}
		row := compareRow{
			Name:    asText(doc["college_name"]),
			Country: asText(doc["country"]),
			Type:    asText(doc["institution_type"]),
			Website: asText(doc["website"]),
			Campus:  asText(doc["campus_area"]),
		}
		row.Established = asText(doc["established"])
		if rankings, ok := doc["rankings"].(bson.M); ok {
			row.QS = asText(rankings["qs_world_rank"])
			row.THE = asText(rankings["the_world_rank"])
			row.ARWU = asText(rankings["arwu_shanghai_rank"])
			row.National = asText(rankings["national_rank"])
		}
		if fees, ok := doc["fees"].(bson.M); ok {
			if ug, ok := fees["UG"].(bson.M); ok {
				row.Tuition = asText(ug["per_year"])
			}
			if row.Tuition == "" {
				if pg, ok := fees["PG"].(bson.M); ok {
					row.Tuition = asText(pg["per_year"])
				}
			}
		}
		if ug, ok := doc["ug_programs"].(bson.A); ok {
			row.UGPrograms = len(ug)
		}
		if pg, ok := doc["pg_programs"].(bson.A); ok {
			row.PGPrograms = len(pg)
		}
		out = append(out, row)
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"colleges": out})
}

func asText(v interface{}) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case int:
		return fmt.Sprintf("%d", x)
	case int32:
		return fmt.Sprintf("%d", x)
	case int64:
		return fmt.Sprintf("%d", x)
	case float64:
		return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.2f", x), "0"), ".")
	default:
		return ""
	}
}
