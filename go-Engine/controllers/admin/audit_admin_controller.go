package admin

import (
	"net/http"
	"strings"

	auditsvc "gobackend/services/audit"
	"gobackend/utils"
)

// AdminListAuditLog — GET /api/admin/audit-logs
func AdminListAuditLog(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 200)
	q := r.URL.Query()
	rows, total, err := auditsvc.List(p.Query, strings.TrimSpace(q.Get("action")),
		strings.TrimSpace(q.Get("from")), strings.TrimSpace(q.Get("to")), p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the audit log"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(
		map[string]interface{}{"count": len(rows), "entries": rows}, total, p))
}
