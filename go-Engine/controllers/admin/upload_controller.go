package admin

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gobackend/services/storage"
	"gobackend/utils"
)

var allowedImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// AdminUploadImage — POST /api/admin/uploads (multipart field "file")
// Stores the image under ./uploads and returns the public URL. SVG is refused
// because it can carry script and would be served from our own origin.
func AdminUploadImage(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Upload is too large (max 10 MB)"})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "No file was uploaded"})
		return
	}
	defer file.Close()

	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	contentType := http.DetectContentType(head)
	ext, ok := allowedImageTypes[contentType]
	if !ok {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Only JPG, PNG, WEBP or GIF images are allowed"})
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Could not read the upload"})
		return
	}

	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	name := fmt.Sprintf("%d-%s%s", timeNowUnix(), hex.EncodeToString(buf), ext)
	// Ignore the client filename entirely; only the sniffed extension is used.
	_ = header

	// Durable store first: the API container's disk disappears on restart.
	if storage.Enabled() {
		err := storage.Put(r.Context(), "uploads/"+name, file, header.Size, contentType)
		if err != nil {
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not store the image in object storage"})
			return
		}
	} else {
		if err := os.MkdirAll("uploads", 0o755); err != nil {
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not store the image"})
			return
		}
		path := filepath.Join("uploads", name)
		out, err := os.Create(path)
		if err != nil {
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not store the image"})
			return
		}
		defer out.Close()
		if _, err := io.Copy(out, file); err != nil {
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save the image"})
			return
		}
	}

	// Absolute URL when the public API base is configured, so the browser on
	// the site origin can load the file from the API origin.
	url := "/uploads/" + strings.TrimPrefix(name, "/")
	if base := storage.PublicAPIBase(); base != "" {
		url = base + url
	}
	utils.RespondJSON(w, http.StatusCreated, map[string]string{
		"url":    url,
		"name":   name,
		"stored": map[bool]string{true: "minio", false: "local"}[storage.Enabled()],
	})
}

func timeNowUnix() int64 { return time.Now().Unix() }
