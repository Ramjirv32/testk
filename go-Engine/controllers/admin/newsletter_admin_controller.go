package admin

import (
	"errors"
	"net/http"

	newssvc "gobackend/services/newsletter"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// AdminListNewsletter — GET /api/admin/newsletter
func AdminListNewsletter(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 200)
	rows, total, err := newssvc.List(p.Query, p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load subscribers"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(
		map[string]interface{}{"count": len(rows), "subscribers": rows}, total, p))
}

// AdminDeleteNewsletter — DELETE /api/admin/newsletter/{id}
func AdminDeleteNewsletter(w http.ResponseWriter, r *http.Request) {
	if err := newssvc.Delete(mux.Vars(r)["id"]); err != nil {
		if errors.Is(err, newssvc.ErrNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not remove the subscriber"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Subscriber removed."})
}
