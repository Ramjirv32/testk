package admin

import (
	"encoding/json"
	"errors"
	"net/http"

	"gobackend/models"
	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

func AdminListBlogs(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	rows, total, err := studentsvc.AdminListBlogsPage(p.Query, p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch blogs"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{"count": len(rows), "blogs": rows}, total, p))
}

func AdminCreateBlog(w http.ResponseWriter, r *http.Request) {
	var req models.BlogRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.CreateBlog(req)
	if err != nil {
		respondBlogError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{"message": "Blog created.", "blog": row})
}

func AdminUpdateBlog(w http.ResponseWriter, r *http.Request) {
	var req models.BlogRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.UpdateBlog(mux.Vars(r)["id"], req)
	if err != nil {
		respondBlogError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Blog updated.", "blog": row})
}

func AdminDeleteBlog(w http.ResponseWriter, r *http.Request) {
	if err := studentsvc.DeleteBlog(mux.Vars(r)["id"]); err != nil {
		respondBlogError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Blog deleted."})
}

func AdminListBlogCategories(w http.ResponseWriter, r *http.Request) {
	rows, err := studentsvc.ListBlogCategories()
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch categories"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(rows), "categories": rows})
}

func AdminCreateBlogCategory(w http.ResponseWriter, r *http.Request) {
	var req models.BlogCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.CreateBlogCategory(req)
	if err != nil {
		respondBlogError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusCreated, map[string]interface{}{"message": "Category created.", "category": row})
}

func AdminUpdateBlogCategory(w http.ResponseWriter, r *http.Request) {
	var req models.BlogCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.UpdateBlogCategory(mux.Vars(r)["id"], req)
	if err != nil {
		respondBlogError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Category updated.", "category": row})
}

func AdminDeleteBlogCategory(w http.ResponseWriter, r *http.Request) {
	if err := studentsvc.DeleteBlogCategory(mux.Vars(r)["id"]); err != nil {
		respondBlogError(w, err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Category deleted."})
}

func respondBlogError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, studentsvc.ErrBlogNotFound):
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, studentsvc.ErrBlogTitle), errors.Is(err, studentsvc.ErrBlogSlug):
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, studentsvc.ErrBlogSlugExists), errors.Is(err, studentsvc.ErrBlogCategoryExists):
		utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not complete the request"})
	}
}
