package student

import (
	"encoding/json"
	"errors"
	"net/http"

	"gobackend/models"
	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

func GetCareerSurveyMeta(w http.ResponseWriter, r *http.Request) {
	utils.RespondJSON(w, http.StatusOK, studentsvc.CareerMeta())
}

func SubmitCareerSurvey(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	var req models.CareerSubmitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.SubmitCareerSurvey(id, req.Answers)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrCareerAnswers), errors.Is(err, studentsvc.ErrCareerValue):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save the career survey"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{
		"message": "Career survey submitted.",
		"result":  row,
	})
}

func GetLatestCareerSurvey(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	row, err := studentsvc.CareerSurveyLatest(id)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the career survey"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"result": row})
}

func GetCareerSurveyByID(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	row, err := studentsvc.CareerSurveyGet(id, mux.Vars(r)["id"])
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the career survey"})
		return
	}
	if row == nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "career survey not found"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"result": row})
}
