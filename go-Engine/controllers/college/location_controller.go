package college

import (
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"

	collegesvc "gobackend/services/college"
	"gobackend/utils"
)

func GetCountries(w http.ResponseWriter, r *http.Request) {
	countries, err := collegesvc.GetDistinctCountries()
	if err != nil {
		// A database failure must not silently become a hardcoded list presented
		// as live data — survey flows depend on the real set.
		utils.RespondServiceUnavailable(w, "GetCountries", err)
		return
	}

	sort.Slice(countries, func(i, j int) bool {
		return fmt.Sprint(countries[i]) < fmt.Sprint(countries[j])
	})

	countryList := make([]map[string]string, 0)
	for _, country := range countries {
		if cName, ok := country.(string); ok {
			cName = strings.TrimSpace(cName)
			if cName != "" {
				countryList = append(countryList, map[string]string{
					"id":   cName,
					"name": cName,
				})
			}
		}
	}

	// If we have absolutely no countries, supplement with defaults
	if len(countryList) == 0 {
		// Empty DB (fresh deployment): the shape must match the live shape —
		// the id is the country name, not a numeric string.
		defaultCountries := []map[string]string{
			{"id": "India", "name": "India"},
			{"id": "United States", "name": "United States"},
			{"id": "United Kingdom", "name": "United Kingdom"},
			{"id": "Canada", "name": "Canada"},
			{"id": "Australia", "name": "Australia"},
			{"id": "Germany", "name": "Germany"},
			{"id": "France", "name": "France"},
			{"id": "Japan", "name": "Japan"},
			{"id": "China", "name": "China"},
			{"id": "Singapore", "name": "Singapore"},
		}
		utils.RespondJSON(w, http.StatusOK, defaultCountries)
		return
	}

	utils.RespondJSON(w, http.StatusOK, countryList)
}

func GetCollegesByCountry(w http.ResponseWriter, r *http.Request) {
	country := r.URL.Query().Get("country")
	if country == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "country parameter required"})
		return
	}

	colleges, err := collegesvc.GetCollegePieStatsByCountry(country)
	if err != nil {
		log.Printf(" Error fetching colleges: %v", err)
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch colleges"})
		return
	}

	collegeList := make([]map[string]interface{}, 0)
	for _, college := range colleges {
		// `data.stats` is the compact, JSON-safe metric set the home page pie
		// renders. Sending the whole student_statistics document produced
		// bson.D ({Key, Value}) payloads that the client could not read.
		collegeList = append(collegeList, map[string]interface{}{
			"id":      college["id"],
			"name":    college["name"],
			"country": college["country"],
			"data":    map[string]interface{}{"stats": college["stats"]},
		})
	}

	utils.RespondJSON(w, http.StatusOK, collegeList)
}
