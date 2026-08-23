package httpapi

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web/static
var staticFS embed.FS

// staticHandler serves embedded frontend assets, defaulting to index.html.
func staticHandler() http.Handler {
	sub, err := fs.Sub(staticFS, "web/static")
	if err != nil {
		panic(err)
	}
	return http.FileServer(http.FS(sub))
}

// NewRouter wires all routes to their handlers.
func NewRouter(h *Handler) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", HandleHealthz)
	mux.HandleFunc("POST /api/v1/parses", h.HandleSubmit)
	mux.HandleFunc("GET /api/v1/parses/{id}", h.HandleGet)
	mux.HandleFunc("GET /api/v1/parses/{id}/result", h.HandleResult)
	mux.HandleFunc("GET /api/v1/parses/{id}/conflicts", h.HandleConflicts)
	mux.HandleFunc("GET /api/v1/parses/{id}/audit", h.HandleAudit)
	mux.HandleFunc("GET /api/v1/parses/{id}/lockfile", h.HandleLockfileExport)
	mux.HandleFunc("POST /api/v1/parses/{id}/lockfile", h.HandleLockfileImport)
	mux.HandleFunc("GET /api/v1/parses/{id}/graph", h.HandleGraph)
	mux.HandleFunc("GET /api/v1/parses/{leftID}/diff/{rightID}", h.HandleDiff)
	mux.HandleFunc("POST /api/v1/parses/{id}/approval", h.HandleCreateApproval)
	mux.HandleFunc("GET /api/v1/parses/{id}/approval", h.HandleGetApproval)
	mux.HandleFunc("POST /api/v1/approvals/{id}/approve", h.HandleApprove)
	mux.HandleFunc("POST /api/v1/approvals/{id}/reject", h.HandleReject)
	mux.HandleFunc("GET /api/v1/approvals", h.HandleListApprovals)
	mux.HandleFunc("GET /api/v1/parses", h.HandleList)

	mux.Handle("/", staticHandler())

	return mux
}
