package college

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"gobackend/config"
	collegesvc "gobackend/services/college"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Public currency endpoints. Rates are stored per currency as "units per 1
// USD" (the same convention the Laravel seeders used) and refreshed daily
// from a public rate feed. Admin edits always win: a document carries a
// rates_locked flag once an admin touches it through the masters CRUD.

var (
	ratesMu          sync.Mutex
	lastRatesRefresh time.Time
)

// GetCurrencies — GET /api/currencies
// Public, read-only: the multi-currency selector needs codes, symbols and
// rates. Values/ranges stay admin-only since they are filter configuration.
func GetCurrencies(w http.ResponseWriter, r *http.Request) {
	refreshRatesIfStale()

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	cur, err := config.TruDB.Collection("currencies").Find(ctx, bson.M{})
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load currencies"})
		return
	}
	defer cur.Close(ctx)

	type currencyOut struct {
		ID           string  `json:"id"`
		Name         string  `json:"name"`
		Symbol       string  `json:"symbol"`
		ExchangeRate float64 `json:"exchange_rate"`
		// Display marks the currencies the public header selector offers.
		// The rest exist so a fee in that currency can be converted.
		Display bool `json:"display"`
	}
	out := make([]currencyOut, 0)
	for cur.Next(ctx) {
		var row bson.M
		if cur.Decode(&row) != nil {
			continue
		}
		id := ""
		switch v := row["_id"].(type) {
		case string:
			id = v
		case primitive.ObjectID:
			id = v.Hex()
		default:
			id = fmt.Sprintf("%v", v)
		}
		rate, _ := row["exchange_rate"].(float64)
		if rate == 0 {
			// ints decode as int32/int64 depending on the driver path
			switch n := row["exchange_rate"].(type) {
			case int32:
				rate = float64(n)
			case int64:
				rate = float64(n)
			case int:
				rate = float64(n)
			}
		}
		name, _ := row["name"].(string)
		symbol, _ := row["symbol"].(string)
		if name == "" {
			continue
		}
		// Rows created before the display flag existed are selector-visible.
		display := true
		if v, ok := row["display"]; ok {
			display, _ = v.(bool)
		}
		out = append(out, currencyOut{ID: id, Name: name, Symbol: symbol, ExchangeRate: rate, Display: display})
	}
	// Stable alphabetical order keeps the 150+ row master readable.
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"currencies": out,
		"base":       "USD",
	})
}

// refreshRatesIfStale pulls current USD-based rates once every 24 hours and
// applies them to currencies the admin has NOT manually overridden. Failures
// are silent: the stored rates are always served, just possibly stale.
func refreshRatesIfStale() {
	ratesMu.Lock()
	defer ratesMu.Unlock()
	if time.Since(lastRatesRefresh) < 24*time.Hour {
		return
	}
	// Mark attempted regardless of outcome so an offline network does not
	// make every public request wait on the upstream timeout.
	lastRatesRefresh = time.Now()

	rates, err := fetchUSDRates()
	if err != nil || len(rates) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	coll := config.TruDB.Collection("currencies")
	cur, err := coll.Find(ctx, bson.M{})
	if err != nil {
		return
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row bson.M
		if cur.Decode(&row) != nil {
			continue
		}
		locked, _ := row["rates_locked"].(bool)
		if locked {
			continue
		}
		name, _ := row["name"].(string)
		code := strings.ToUpper(strings.TrimSpace(name))
		rate, ok := rates[code]
		if !ok || rate <= 0 {
			continue
		}
		_, _ = coll.UpdateOne(ctx, bson.M{"_id": row["_id"]}, bson.M{"$set": bson.M{
			"exchange_rate": rate,
			"rates_source":  "open.er-api.com",
			"rates_updated": time.Now().UTC(),
		}})
	}
}

// fetchUSDRates reads https://open.er-api.com/v6/latest/USD — a free,
// keyless, well-established rate feed — and returns units-per-USD per code.
func fetchUSDRates() (map[string]float64, error) {
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get("https://open.er-api.com/v6/latest/USD")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rate feed returned %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var payload struct {
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	return payload.Rates, nil
}

// GetCountryCurrencies — GET /api/country-currencies
// Public lookup used by the survey budget picker: country name → ISO code.
// Seeded for 190+ countries (services/college/currency_service.go) so a new
// destination works without a code change.
func GetCountryCurrencies(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	rows, err := collegesvc.GetCountryCurrencyMap(ctx)
	if err != nil {
		utils.RespondServiceUnavailable(w, "GetCountryCurrencies", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"map": rows})
}
