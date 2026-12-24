package college

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	collegesvc "gobackend/services/college"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
)

// normalizeIncomingName undoes repeated URL-encoding. Some clients pass a name
// that was already encoded (e.g. "AGSM%2520at%2520UNSW"), which never matches
// MongoDB/Redis and used to trigger an unnecessary extraction pipeline.
func normalizeIncomingName(raw string) string {
	name := strings.TrimSpace(raw)
	for i := 0; i < 5; i++ {
		decoded, err := url.PathUnescape(name)
		if err != nil || decoded == name {
			break
		}
		name = decoded
	}
	return strings.TrimSpace(name)
}

func GetCollegeStatistics(w http.ResponseWriter, r *http.Request) {
	collegeName := normalizeIncomingName(r.URL.Query().Get("college_name"))
	country := strings.TrimSpace(r.URL.Query().Get("country"))
	location := strings.TrimSpace(r.URL.Query().Get("city")) // "city" in UI map to "location" in backend

	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "college_name required"})
		return
	}

	// QS directory profiles are already normalized and should be returned
	// before invoking name validation or starting the general crawler.
	qsCtx, qsCancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer qsCancel()
	var qsProfile bson.M
	// A full, approved college_details record always wins: the QS profile and
	// ranking shortcuts only exist for universities that have no enriched
	// record yet. Serving the profile first hid overview/student-statistics
	// fields from the details page. Matching is case/accent-insensitive
	// (public URL slugs are upper-cased and older frontend sluggers dropped
	// accent letters, e.g. ADA-UNIVERSITY, UNIVERSIDAD-DE-CONCEPCI-N), so
	// detection goes through the same flexible resolver as the main lookup.
	hasFullRecord := false
	if mc, merr := collegesvc.GetCollegeFromCache(collegeName); merr == nil && mc != nil && mc.ApprovalStatus == "approved" {
		hasFullRecord = true
	}
	if !hasFullRecord {
		// A record exists but is not approved yet: the public page is not
		// available. Returning the QS "live syncing" lite profile here made
		// pending colleges look permanently in-progress.
		if _, rerr := collegesvc.ResolveCollegeDoc(qsCtx, config.CollegeCollection, "college_name", collegeName, bson.M{}); rerr == nil {
			respondCollegeNotFound(w)
			return
		}
		if profDoc, perr := collegesvc.ResolveCollegeDoc(qsCtx, config.QSUniversityProfilesCollection, "college_name", collegeName, bson.M{}); perr == nil {
			qsProfile = profDoc
			delete(qsProfile, "_id")
			delete(qsProfile, "key")
			profName := fmt.Sprint(qsProfile["college_name"])
			if profName == "" {
				profName = collegeName
			}
			go collegesvc.TrackCollegeSearch(profName, fmt.Sprint(qsProfile["country"]))
			utils.RespondJSON(w, http.StatusOK, qsProfile)
			return
		}
	}
	var qsRanking bson.M
	if !hasFullRecord {
		if rankDoc, rerr := collegesvc.ResolveCollegeDoc(qsCtx, config.QSRankingsCollection, "name", collegeName, bson.M{}); rerr == nil {
			qsRanking = rankDoc
			cName := fmt.Sprint(qsRanking["name"])
			if cName == "" {
				cName = collegeName
			}
			cCountry := fmt.Sprint(qsRanking["country"])
			go collegesvc.TrackCollegeSearch(cName, cCountry)
			go func() {
				_, _ = collegesvc.EnsureCollegeDetailPipeline(cName, cCountry, cName)
			}()
			utils.RespondJSON(w, http.StatusOK, bson.M{
				"college_name": cName, "country": cCountry,
				"location": qsRanking["location"], "logo_path": qsRanking["logo_path"],
				"source": "QS", "source_url": qsRanking["inner_url"], "website": qsRanking["inner_url"],
				"summary":         "This QS university profile is in the managed scraping queue. Detailed sections will appear automatically when processing completes.",
				"approval_status": "fetching", "profile_pending": true,
				"qs_profile": bson.M{"rank": qsRanking["rank"], "score": qsRanking["score"]},
				"programs":   bson.M{"ug_programs": bson.A{}, "pg_programs": bson.A{}, "phd_programs": bson.A{}, "departments": bson.A{}},
				"filters":    bson.M{"disciplines": bson.A{}, "formats": bson.A{}, "degrees": bson.A{}, "special_programs": bson.A{}},
			})
			return
		}
	}

	// 1. Check Redis and MongoDB cache first before remote validation
	if redisCollege, redisErr := redisService.GetCollegeFromRedis(collegeName); redisErr == nil {
		if !publiclyVisible(redisCollege) {
			respondCollegeNotFound(w)
			return
		}
		log.Printf(" Redis HIT for: %s (status: %s)", collegeName, redisCollege.ApprovalStatus)
		go collegesvc.TrackCollegeSearch(redisCollege.CollegeName, redisCollege.Country)
		utils.RespondJSON(w, http.StatusOK, utils.JSONSafe(redisCollege))
		return
	}
	if mongoCollege, mongoErr := collegesvc.GetCollegeFromCache(collegeName); mongoErr == nil && mongoCollege != nil {
		if !publiclyVisible(mongoCollege) {
			respondCollegeNotFound(w)
			return
		}
		log.Printf(" MongoDB HIT for: %s (status: %s)", collegeName, mongoCollege.ApprovalStatus)
		go redisService.SaveCollegeToRedis(mongoCollege)
		go collegesvc.TrackCollegeSearch(mongoCollege.CollegeName, mongoCollege.Country)
		utils.RespondJSON(w, http.StatusOK, utils.JSONSafe(mongoCollege))
		return
	}

	// Search MongoDB / Redis exclusively by the requested college name without artificial normalization
	log.Printf(" Fetching stats for: %s", collegeName)

	var mongoCollege *models.CollegeStats
	var mongoErr error

	redisCollege, redisErr := redisService.GetCollegeFromRedis(collegeName)
	if redisErr == nil {
		if !publiclyVisible(redisCollege) {
			respondCollegeNotFound(w)
			return
		}
		log.Printf(" Redis HIT for: %s (status: %s)", collegeName, redisCollege.ApprovalStatus)
		go collegesvc.TrackCollegeSearch(redisCollege.CollegeName, redisCollege.Country)
		utils.RespondJSON(w, http.StatusOK, utils.JSONSafe(redisCollege))
		return
	}

	log.Printf("ℹ️ Cache MISS for: %s, checking MongoDB...", collegeName)

	// TRY EXACT MATCH FIRST (most reliable for IDs/scraped names)
	err := config.CollegeCollection.FindOne(context.TODO(), bson.M{
		"college_name":    collegeName,
		"approval_status": "approved",
	}).Decode(&mongoCollege)

	if err != nil {
		log.Printf(" Exact FindOne failed for '%s': %v, trying GetCollegeFromCache...", collegeName, err)
		// FALLBACK: CASE INSENSITIVE REGEX (for natural language search)
		mongoCollege, mongoErr = collegesvc.GetCollegeFromCache(collegeName)
		if mongoErr != nil {
			log.Printf(" GetCollegeFromCache failed for '%s': %v", collegeName, mongoErr)
		}
	} else {
		mongoErr = nil
	}

	if mongoErr == nil && mongoCollege != nil {
		if !publiclyVisible(mongoCollege) {
			respondCollegeNotFound(w)
			return
		}
		log.Printf(" MongoDB HIT for: %s (status: %s)", collegeName, mongoCollege.ApprovalStatus)

		go redisService.SaveCollegeToRedis(mongoCollege)

		go collegesvc.TrackCollegeSearch(mongoCollege.CollegeName, mongoCollege.Country)
		utils.RespondJSON(w, http.StatusOK, utils.JSONSafe(mongoCollege))
		return
	}

	log.Printf("ℹ️ MongoDB MISS for: %s, auto-triggering DeepSeek extraction pipeline...", collegeName)

	// The trigger itself is a fast async hand-off (the extraction service returns
	// 202 immediately), so run it inline: if the service is unreachable we must
	// not tell the caller scraping started — the frontend would poll forever.
	targetCountry := country
	if strings.TrimSpace(targetCountry) == "" {
		targetCountry = "India"
	}
	if err := collegesvc.TriggerDeepSeekExtraction(collegeName, targetCountry, location, false); err != nil {
		if errors.Is(err, collegesvc.ErrDeepSeekDisabled) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{
				"error":  "This institution is not in our database yet.",
				"code":   "not_found",
				"status": "not_found",
			})
			return
		}
		log.Printf(" [DeepSeek] trigger failed for %s: %v", collegeName, err)
		utils.RespondJSON(w, http.StatusBadGateway, map[string]string{
			"error":  "This institution is not in our database yet, and the data extraction service is temporarily unavailable. Please try again in a few minutes.",
			"code":   "service_unavailable",
			"status": "extraction_unavailable",
		})
		return
	}
	log.Printf(" [DeepSeek] extraction started for %s (%s)", collegeName, targetCountry)

	utils.RespondJSON(w, http.StatusAccepted, map[string]string{
		"message":  "This institution is not in our database yet. Data extraction has started — this usually takes a few minutes.",
		"status":   "scraping_started",
		"pipeline": "deepseek",
	})
}

// publiclyVisible reports whether a stored college may be served by the public
// statistics endpoint. Only approved documents are public; pending/rejected
// documents stay behind the admin API.
func publiclyVisible(c *models.CollegeStats) bool {
	return c != nil && c.ApprovalStatus == "approved"
}

func respondCollegeNotFound(w http.ResponseWriter) {
	utils.RespondError(w, http.StatusNotFound, utils.CodeNotFound,
		"We couldn't find that institution in our directory.")
}
