// Package handler owns HTTP routing and JSON serialization only.
package handler

import (
	"encoding/json"
	"net/http"
	"winter-demo-api/service"
	"winter-demo-api/store"
)

type Page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
	Page  int `json:"page"`
	Size  int `json:"size"`
}

type Handler struct {
	svc *service.Service
}

func New(s *service.Service) *Handler {
	return &Handler{svc: s}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func toAny(items []store.Cluster) []any {
	out := make([]any, len(items))
	for i, v := range items {
		out[i] = v
	}
	return out
}

func toAnyTasks(items []store.Task) []any {
	out := make([]any, len(items))
	for i, v := range items {
		out[i] = v
	}
	return out
}

func (h *Handler) Router() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "mode": "demo", "db": "in-memory"})
	})

	mux.HandleFunc("/v1/me", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, h.svc.CurrentUser())
	})

	mux.HandleFunc("/v1/clusters", func(w http.ResponseWriter, r *http.Request) {
		items := h.svc.ListClusters(r.URL.Query().Get("capability"))
		writeJSON(w, http.StatusOK, Page[any]{Items: toAny(items), Total: len(items), Page: 1, Size: 100})
	})

	mux.HandleFunc("/v1/tasks", func(w http.ResponseWriter, r *http.Request) {
		items := h.svc.ListTasks(r.URL.Query().Get("status"))
		writeJSON(w, http.StatusOK, Page[any]{Items: toAnyTasks(items), Total: len(items), Page: 1, Size: 100})
	})

	mux.HandleFunc("/v1/system/queue", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"depth": h.svc.QueueDepth(), "oldest_task_age_seconds": 372, "mode": "demo",
		})
	})

	return mux
}
