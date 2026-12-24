package routes

import (
	blogctrl "gobackend/controllers/blog"

	"github.com/gorilla/mux"
)

func setupPublicBlogRoutes(r *mux.Router) {
	r.HandleFunc("/api/blogs", blogctrl.List).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/blogs/{slug}", blogctrl.GetBySlug).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/blog-categories", blogctrl.Categories).Methods("GET", "OPTIONS")
}
