package admin

import (
	"encoding/json"
	"errors"
	"net/http"

	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

type disciplineRequest struct {
	Name     string   `json:"name"`
	Keywords []string `json:"keywords"`
	Status   int      `json:"status"`
}

func AdminListDisciplines(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	rows, total, err := studentsvc.AdminListDisciplines(p.Query, p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch disciplines"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"count":       len(rows),
		"disciplines": rows,
	}, total, p))
}

func AdminCreateDiscipline(w http.ResponseWriter, r *http.Request) {
	var req disciplineRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.CreateDiscipline(req.Name, req.Keywords, req.Status)
	if err != nil {
		respondDisciplineError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{"message": "Discipline created.", "discipline": row})
}

func AdminUpdateDiscipline(w http.ResponseWriter, r *http.Request) {
	var req disciplineRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.UpdateDiscipline(mux.Vars(r)["id"], req.Name, req.Keywords, req.Status)
	if err != nil {
		respondDisciplineError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Discipline updated.", "discipline": row})
}

func AdminDeleteDiscipline(w http.ResponseWriter, r *http.Request) {
	if err := studentsvc.DeleteDiscipline(mux.Vars(r)["id"]); err != nil {
		respondDisciplineError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Discipline deleted."})
}

func respondDisciplineError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, studentsvc.ErrDisciplineNotFound):
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, studentsvc.ErrDisciplineName):
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, studentsvc.ErrDisciplineExists):
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not complete the request"})
	}
}
