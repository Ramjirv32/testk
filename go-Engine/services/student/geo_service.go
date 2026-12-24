package studentsvc

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Location lookups for the profile editor (country → state → city).
//
// The public countriesnow.space dataset powers the site's search modal; the
// same source is proxied here so the student area is not at the mercy of
// browser CORS rules and repeated dropdown selections stay fast. Results are
// cached in-process for a day.
const geoAPIBase = "https://countriesnow.space/api/v0.1"

var (
	geoClient = &http.Client{Timeout: 10 * time.Second}
	geoCache  sync.Map
	geoTTL    = 24 * time.Hour
)

type geoEntry struct {
	values  []string
	expires time.Time
}

func geoFetch(path string, target interface{}) error {
	req, err := http.NewRequest(http.MethodGet, geoAPIBase+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := geoClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("location service returned %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(target)
}

func geoRead(key string) ([]string, bool) {
	if raw, ok := geoCache.Load(key); ok {
		entry := raw.(geoEntry)
		if time.Now().Before(entry.expires) {
			return entry.values, true
		}
		geoCache.Delete(key)
	}
	return nil, false
}

func geoWrite(key string, values []string) []string {
	geoCache.Store(key, geoEntry{values: values, expires: time.Now().Add(geoTTL)})
	return values
}

// GeoCountries returns every country name, alphabetically.
func GeoCountries() ([]string, error) {
	if values, ok := geoRead("countries"); ok {
		return values, nil
	}

	var payload struct {
		Error bool `json:"error"`
		Data  []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := geoFetch("/countries/positions", &payload); err != nil {
		return nil, err
	}
	if payload.Error || len(payload.Data) == 0 {
		return nil, errors.New("no countries returned")
	}

	seen := make(map[string]struct{}, len(payload.Data))
	names := make([]string, 0, len(payload.Data))
	for _, c := range payload.Data {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	sort.Strings(names)
	return geoWrite("countries", names), nil
}

// GeoStates returns the states/provinces of one country.
func GeoStates(country string) ([]string, error) {
	country = strings.TrimSpace(country)
	if country == "" {
		return nil, errors.New("country is required")
	}
	key := "states:" + strings.ToLower(country)
	if values, ok := geoRead(key); ok {
		return values, nil
	}

	var payload struct {
		Error bool `json:"error"`
		Data  struct {
			States []struct {
				Name string `json:"name"`
			} `json:"states"`
		} `json:"data"`
	}
	if err := geoFetch("/countries/states/q?country="+url.QueryEscape(country), &payload); err != nil {
		return nil, err
	}
	if payload.Error {
		return nil, errors.New("no states returned for " + country)
	}

	names := make([]string, 0, len(payload.Data.States))
	for _, s := range payload.Data.States {
		if name := strings.TrimSpace(s.Name); name != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return geoWrite(key, names), nil
}

// GeoCities returns the cities of one state inside a country.
func GeoCities(country, state string) ([]string, error) {
	country = strings.TrimSpace(country)
	state = strings.TrimSpace(state)
	if country == "" || state == "" {
		return nil, errors.New("country and state are required")
	}
	key := "cities:" + strings.ToLower(country) + ":" + strings.ToLower(state)
	if values, ok := geoRead(key); ok {
		return values, nil
	}

	var payload struct {
		Error bool     `json:"error"`
		Data  []string `json:"data"`
	}
	if err := geoFetch("/countries/state/cities/q?country="+url.QueryEscape(country)+"&state="+url.QueryEscape(state), &payload); err != nil {
		return nil, err
	}
	if payload.Error {
		return nil, errors.New("no cities returned for " + state)
	}

	names := make([]string, 0, len(payload.Data))
	for _, c := range payload.Data {
		if name := strings.TrimSpace(c); name != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return geoWrite(key, names), nil
}
