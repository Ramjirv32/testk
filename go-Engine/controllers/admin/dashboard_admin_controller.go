package admin

import (
	"context"
	"net/http"
	"time"

	"gobackend/config"
	collegesvc "gobackend/services/college"
	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
)

func GetAdminDashboardStats(w http.ResponseWriter, r *http.Request) {
	pendingColleges, pendingErr := collegesvc.GetPendingColleges()
	approvedCount, approvedErr := collegesvc.CountApprovedColleges()
	redisStats, _ := redisService.GetRedisStats()

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	// Match the live-student filter used by the aggregates below, so a failed
	// aggregate query cannot fall back to a total that includes archived users.
	totalStudents, err := config.UserCollection.CountDocuments(ctx, bson.M{"role": "user", "deleted_at": bson.M{"$exists": false}})
	if err != nil {
		totalStudents = 0
	}
	// Zeros produced by failures look exactly like real zeros. Tell the admin
	// the numbers are incomplete instead of presenting them as fact.
	dataIncomplete := pendingErr != nil || approvedErr != nil || err != nil

	payload := map[string]interface{}{
		"data_incomplete":   dataIncomplete,
		"total_students":    totalStudents,
		"pending_colleges":  len(pendingColleges),
		"approved_colleges": approvedCount,
		"pending_count":     len(pendingColleges),
		"approved_count":    approvedCount,
		"redis_stats":       redisStats,
	}
	if aggregates, aggErr := studentsvc.AdminDashboardAggregates(); aggErr == nil {
		for key, value := range aggregates {
			payload[key] = value
		}
		// The aggregates map also carries data_incomplete; never let a false
		// there overwrite a true from the college/user counts above.
		if inc, ok := aggregates["data_incomplete"].(bool); ok && inc {
			payload["data_incomplete"] = true
		}
	} else {
		payload["data_incomplete"] = true
	}
	utils.RespondJSON(w, http.StatusOK, payload)
}
