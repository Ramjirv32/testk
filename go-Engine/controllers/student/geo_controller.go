package student

import (
	"net/http"

	studentsvc "gobackend/services/student"
	"gobackend/utils"
)

// GeoCountries — GET /api/geo/countries
func GeoCountries(w http.ResponseWriter, r *http.Request) {
	countries, err := studentsvc.GeoCountries()
	if err != nil {
		utils.RespondJSON(w, http.StatusBadGateway, map[string]string{"error": "Could not load countries"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"countries": countries})
}

// GeoStates — GET /api/geo/states?country=India
func GeoStates(w http.ResponseWriter, r *http.Request) {
	country := r.URL.Query().Get("country")
	states, err := studentsvc.GeoStates(country)
	if err != nil {
		utils.RespondJSON(w, http.StatusBadGateway, map[string]string{"error": "Could not load states"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"states": states})
}

// GeoCities — GET /api/geo/cities?country=India&state=Karnataka
func GeoCities(w http.ResponseWriter, r *http.Request) {
	country := r.URL.Query().Get("country")
	state := r.URL.Query().Get("state")
	cities, err := studentsvc.GeoCities(country, state)
	if err != nil {
		utils.RespondJSON(w, http.StatusBadGateway, map[string]string{"error": "Could not load cities"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"cities": cities})
}
