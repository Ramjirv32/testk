package qsranking

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	qsrankingsvc "gobackend/services/qsranking"
	"gobackend/utils"
)

// AdminScheduleSettings — GET/PUT /api/admin/qs-rankings/schedule-settings
func AdminScheduleSettings(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	if r.Method == http.MethodGet {
		settings, err := qsrankingsvc.LoadScheduleSettings(ctx)
		if err != nil {
			utils.RespondInternalError(w, "qs schedule settings", err)
			return
		}
		utils.RespondJSON(w, http.StatusOK, settings)
		return
	}

	var in qsrankingsvc.QSScheduleSettings
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "The settings are not valid JSON.")
		return
	}
	saved, err := qsrankingsvc.SaveScheduleSettings(ctx, in)
	if err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, err.Error())
		return
	}
	utils.RespondJSON(w, http.StatusOK, saved)
}
