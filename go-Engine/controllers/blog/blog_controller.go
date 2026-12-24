package blog

import (
	"errors"
	"net/http"

	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

func List(w http.ResponseWriter, r *http.Request) {
	rows, err := studentsvc.ListBlogs(false)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load blogs"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(rows), "blogs": rows})
}

func GetBySlug(w http.ResponseWriter, r *http.Request) {
	row, err := studentsvc.GetBlogBySlug(mux.Vars(r)["slug"])
	if err != nil {
		if errors.Is(err, studentsvc.ErrBlogNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the blog"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"blog": row})
}

func Categories(w http.ResponseWriter, r *http.Request) {
	rows, err := studentsvc.ListBlogCategories()
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load categories"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"categories": rows})
}
