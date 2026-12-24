package admin

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"gobackend/models"
	collegesvc "gobackend/services/college"
	"gobackend/services/messaging"
	"gobackend/services/realtime"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

func GetPendingColleges(w http.ResponseWriter, r *http.Request) {
	colleges, err := collegesvc.GetPendingColleges()
	if err != nil {
		log.Printf(" Error fetching pending colleges: %v", err)
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Failed to fetch pending colleges",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"count":    len(colleges),
		"colleges": colleges,
	})
}

func ApproveCollege(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	collegeName := vars["name"]

	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "College name required",
		})
		return
	}

	adminEmail := r.Header.Get("X-User-Email")

	err := collegesvc.ApproveCollege(collegeName, adminEmail)
	if err != nil {
		if errors.Is(err, collegesvc.ErrCollegeNotFound) {
			utils.RespondError(w, http.StatusNotFound, "No college found with that name.", "college_not_found")
			return
		}
		utils.RespondInternalError(w, "ApproveCollege", err)
		return
	}
	// Queue the approved college for ragv2 indexing into tru_college_sections_v2.
	enqueueRAGV2ForName(collegeName, ragV2ActionUpsert)

	college, err := collegesvc.GetApprovedCollegeByName(collegeName)
	if err != nil {
		log.Printf(" College approved but failed to fetch: %v", err)
	} else {
		// A pending document may still be cached for up to 24 h. Flush it so the
		// public read paths immediately serve the approved copy (parity with
		// reject/edit/delete).
		if err := redisService.DeleteCollegeFromRedis(collegeName); err != nil {
			log.Printf(" Failed to delete approved college from Redis cache: %v", err)
		}
		if err := messaging.PublishCollegeUpdated(collegeName); err != nil {
			log.Printf(" Failed to publish RabbitMQ event: %v", err)
		}

		collegeData := map[string]interface{}{
			"id":      college.CollegeName,
			"name":    college.CollegeName,
			"country": college.Country,
			"data":    college.StudentStatistics,
		}
		realtime.BroadcastNewCollege(college.Country, collegeData)
		realtime.BroadcastCollegeApproved(collegeName, adminEmail)
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "College approved successfully",
		"college": collegeName,
	})
}

func RejectCollege(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	collegeName := vars["name"]

	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "College name required",
		})
		return
	}

	err := collegesvc.RejectCollege(collegeName)
	if err != nil {
		if errors.Is(err, collegesvc.ErrCollegeNotFound) {
			utils.RespondError(w, http.StatusNotFound, "No college found with that name.", "college_not_found")
			return
		}
		utils.RespondInternalError(w, "RejectCollege", err)
		return
	}
	// Rejected (unapproved) colleges must be pruned from the derived Qdrant v2 index.
	enqueueRAGV2ForName(collegeName, ragV2ActionDelete)

	redisService.DeleteCollegeFromRedis(collegeName)

	realtime.BroadcastCollegeRejected(collegeName)

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "College rejected successfully",
		"college": collegeName,
	})
}

func DeleteCollege(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	collegeName := vars["name"]

	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "College name required",
		})
		return
	}

	// Resolve the canonical college ID before the document disappears so the
	// outbox delete can match its Qdrant v2 points by college_id.
	collegeID := resolveCollegeIDByName(collegeName)
	err := collegesvc.DeleteCollege(collegeName)
	if err != nil {
		if errors.Is(err, collegesvc.ErrCollegeNotFound) {
			utils.RespondError(w, http.StatusNotFound, "No college found with that name.", "college_not_found")
			return
		}
		utils.RespondInternalError(w, "DeleteCollege", err)
		return
	}
	if collegeID == "" {
		collegeID = collegeName
	}
	enqueueRAGV2Outbox(collegeID, ragV2ActionDelete)

	// Flush the cached copy directly. The RabbitMQ consumer may be down, and a
	// stale deleted college would keep serving from Redis for up to 24 hours.
	if err := redisService.DeleteCollegeFromRedis(collegeName); err != nil {
		log.Printf(" Failed to delete college from Redis cache: %v", err)
	}

	if err := messaging.PublishCollegeUpdated(collegeName); err != nil {
		log.Printf(" Failed to publish RabbitMQ event: %v", err)
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "College deleted successfully",
		"college": collegeName,
	})
}

func SyncCollegeWithRedis(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	collegeName := vars["name"]

	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "College name required",
		})
		return
	}

	err := redisService.CompareAndSyncWithDB(collegeName)
	if err != nil {
		log.Printf(" Error syncing college: %v", err)
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Failed to sync college",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "College synced successfully",
		"college": collegeName,
	})
}

func UpdateCollege(w http.ResponseWriter, r *http.Request) {
	var college models.CollegeStats
	if err := json.NewDecoder(r.Body).Decode(&college); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid request body",
		})
		return
	}

	if college.CollegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "College name is required",
		})
		return
	}

	// Never let the edit path flip moderation state or overwrite curated stats
	// wholesale — approval_status/approved_*/created_at are owned elsewhere.
	college.ApprovalStatus = ""
	err := collegesvc.UpdateCollege(&college)
	if err != nil {
		if errors.Is(err, collegesvc.ErrCollegeNotFound) {
			utils.RespondError(w, http.StatusNotFound, "No college found with that name.", "college_not_found")
			return
		}
		utils.RespondInternalError(w, "UpdateCollege", err)
		return
	}
	// Approved edits refresh the indexed section payloads; unapproved docs are pruned.
	enqueueRAGV2ForName(college.CollegeName, ragV2ActionUpsert)

	if err := redisService.DeleteCollegeFromRedis(college.CollegeName); err != nil {
		log.Printf(" Failed to delete college from Redis cache: %v", err)
	} else {
		log.Printf(" Immediately invalidated Redis cache for: %s", college.CollegeName)
	}

	if err := messaging.PublishCollegeUpdated(college.CollegeName); err != nil {
		log.Printf(" Failed to publish RabbitMQ event: %v", err)
	} else {
		log.Printf(" Published cache update event via RabbitMQ for: %s", college.CollegeName)
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "College updated successfully",
		"college": college.CollegeName,
	})
}
