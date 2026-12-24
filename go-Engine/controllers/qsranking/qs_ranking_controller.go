package qsranking

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"gobackend/models"
	qsrankingsvc "gobackend/services/qsranking"
	"gobackend/utils"
)

func GetConfig(w http.ResponseWriter, _ *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	settings, err := qsrankingsvc.EnsureSettings(ctx)
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, settings)
}

func List(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, _ := strconv.Atoi(query.Get("page"))
	perPage, _ := strconv.Atoi(query.Get("limit"))
	year, _ := strconv.Atoi(query.Get("year"))
	rankMin, _ := strconv.Atoi(query.Get("rank_min"))
	rankMax, _ := strconv.Atoi(query.Get("rank_max"))
	scoreMin, _ := strconv.ParseFloat(query.Get("score_min"), 64)
	tuitionMax, _ := strconv.Atoi(query.Get("tuition_max"))
	filters := qsrankingsvc.RankingFilters{
		Search: query.Get("search"), Country: query.Get("country"),
		RankMin: rankMin, RankMax: rankMax, ScoreMin: scoreMin,
		Discipline: query.Get("discipline"), TuitionMax: tuitionMax,
		UniversityType: query.Get("university_type"), Format: query.Get("format"),
		Degree: query.Get("degree"), SpecialProgram: query.Get("special_program"),
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	response, err := qsrankingsvc.ListRankings(ctx, page, perPage, year, filters)
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, response)
}

func UpdateConfig(w http.ResponseWriter, r *http.Request) {
	var settings models.QSScraperSettings
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&settings); err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "The settings data is not valid JSON. Check the request body and try again.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	saved, err := qsrankingsvc.SaveSettings(ctx, settings)
	if err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "The data sent could not be saved. Please review it and try again.")
		return
	}
	utils.RespondJSON(w, http.StatusOK, saved)
}

func Schedule(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	status, err := qsrankingsvc.GetScheduleStatus(ctx, time.Now().UTC())
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, status)
}

func Import(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	count, err := qsrankingsvc.ImportDefaultRankings(ctx)
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	profileCount, profileErr := qsrankingsvc.ImportDefaultProfiles(ctx)
	if profileErr != nil {
		utils.RespondInternalError(w, "qsranking profile import", profileErr)
		return
	}
	qsrankingsvc.InvalidateRankingListCache(ctx)
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"imported_count": count, "imported_profiles": profileCount, "collection": "qs_rankings"})
}

func DirectoryList(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, _ := strconv.Atoi(query.Get("page"))
	limit, _ := strconv.Atoi(query.Get("limit"))
	year, _ := strconv.Atoi(query.Get("year"))
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	response, err := qsrankingsvc.ListDirectory(ctx, page, limit, year, qsrankingsvc.RankingFilters{
		Search:         query.Get("search"),
		Country:        query.Get("country"),
		Discipline:     query.Get("discipline"),
		Format:         query.Get("format"),
		Degree:         query.Get("degree"),
		SpecialProgram: query.Get("special_program"),
	})
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, response)
}

func DirectoryConfig(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if r.Method == http.MethodGet {
		settings, err := qsrankingsvc.EnsureDirectorySettings(ctx)
		if err != nil {
			utils.RespondInternalError(w, "qsranking request", err)
			return
		}
		utils.RespondJSON(w, http.StatusOK, settings)
		return
	}
	var settings models.QSScraperSettings
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&settings); err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "The settings data is not valid JSON. Check the request body and try again.")
		return
	}
	saved, err := qsrankingsvc.SaveDirectorySettings(ctx, settings)
	if err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "The data sent could not be saved. Please review it and try again.")
		return
	}
	utils.RespondJSON(w, http.StatusOK, saved)
}

func DirectorySchedule(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	status, err := qsrankingsvc.GetDirectoryScheduleStatus(ctx, time.Now().UTC())
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, status)
}

func DirectoryImport(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	count, err := qsrankingsvc.ImportDefaultDirectory(ctx)
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"imported_count": count, "collection": "qs_university_directory"})
}
