// Demo API server for the storage platform prototype.
// This is NOT the production server (../../../../server). It serves in-memory
// mock data only, so the prototype can be reviewed without PostgreSQL.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type cluster struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	FSID        string `json:"fsid"`
	AZID        string `json:"az_id"`
	Capability  string `json:"capability"`
	CephVersion string `json:"ceph_version"`
	Health      string `json:"health"`
	DriftState  string `json:"drift_state"`
	Region      string `json:"region"`
	Zone        string `json:"zone"`
	UsedPct     int    `json:"used_pct"`
	TotalTiB    int    `json:"total_tib"`
}

type task struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Target    string `json:"target"`
	ClusterID string `json:"cluster_id"`
	Status    string `json:"status"`
	Progress  int    `json:"progress"`
	User      string `json:"user"`
	CreatedAt string `json:"created_at"`
}

type page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
	Page  int `json:"page"`
	Size  int `json:"size"`
}

type store struct {
	mu       sync.RWMutex
	clusters []cluster
	tasks    []task
}

func seed() *store {
	now := time.Now().Format("01-02 15:04")
	return &store{
		clusters: []cluster{
			{ID: "c-001", Name: "ceph-prod", FSID: "8f3a...", AZID: "z-north-1", Capability: "RBD", CephVersion: "17.2.6", Health: "HEALTH_OK", DriftState: "in_sync", Region: "r-north", Zone: "z-north-1", UsedPct: 78, TotalTiB: 240},
			{ID: "c-002", Name: "ceph-test", FSID: "2b7c...", AZID: "z-north-1", Capability: "RBD", CephVersion: "17.2.6", Health: "HEALTH_OK", DriftState: "in_sync", Region: "r-north", Zone: "z-north-1", UsedPct: 45, TotalTiB: 80},
			{ID: "c-003", Name: "obj-gateway", FSID: "d91e...", AZID: "z-east-1", Capability: "RGW", CephVersion: "17.2.6", Health: "HEALTH_WARN", DriftState: "in_sync", Region: "r-east", Zone: "z-east-1", UsedPct: 63, TotalTiB: 60},
			{ID: "c-004", Name: "fs-share", FSID: "a04f...", AZID: "z-east-1", Capability: "CephFS", CephVersion: "17.2.6", Health: "HEALTH_OK", DriftState: "in_sync", Region: "r-east", Zone: "z-east-1", UsedPct: 51, TotalTiB: 30},
		},
		tasks: []task{
			{ID: "T-2841", Type: "pool.create", Target: "vol-newdata", ClusterID: "c-001", Status: "running", Progress: 68, User: "storage-01", CreatedAt: now},
			{ID: "T-2840", Type: "osd.create", Target: "pool-ceph-a", ClusterID: "c-001", Status: "success", Progress: 100, User: "admin", CreatedAt: now},
			{ID: "T-2839", Type: "cluster.sync", Target: "ceph-prod", ClusterID: "c-001", Status: "failed", Progress: 45, User: "storage-01", CreatedAt: now},
			{ID: "T-2838", Type: "cluster.import", Target: "obj-gateway", ClusterID: "c-003", Status: "success", Progress: 100, User: "admin", CreatedAt: now},
		},
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *store) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "mode": "demo", "db": "in-memory"})
	})

	mux.HandleFunc("/v1/me", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"id": "u-001", "username": "admin", "role": "admin", "scope": "global", "source": "local",
		})
	})

	mux.HandleFunc("/v1/clusters", func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		defer s.mu.RUnlock()
		capability := r.URL.Query().Get("capability")
		items := make([]cluster, 0)
		for _, c := range s.clusters {
			if capability == "" || c.Capability == capability {
				items = append(items, c)
			}
		}
		writeJSON(w, http.StatusOK, page[cluster]{Items: items, Total: len(items), Page: 1, Size: 100})
	})

	mux.HandleFunc("/v1/tasks", func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		defer s.mu.RUnlock()
		status := r.URL.Query().Get("status")
		items := make([]task, 0)
		for _, t := range s.tasks {
			if status == "" || t.Status == status {
				items = append(items, t)
			}
		}
		writeJSON(w, http.StatusOK, page[task]{Items: items, Total: len(items), Page: 1, Size: 100})
	})

	mux.HandleFunc("/v1/system/queue", func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		defer s.mu.RUnlock()
		running := 0
		for _, t := range s.tasks {
			if t.Status == "running" {
				running++
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"depth": running, "oldest_task_age_seconds": 372, "mode": "demo",
		})
	})

	return mux
}

func main() {
	addr := os.Getenv("DEMO_LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18081"
	}
	s := seed()
	server := &http.Server{
		Addr:              addr,
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("demo api listening on http://%s (in-memory data, NOT production)", addr)
	log.Printf("try: curl http://%s/healthz", addr)
	if err := server.ListenAndServe(); err != nil && !strings.Contains(err.Error(), "closed") {
		log.Fatal(fmt.Errorf("server error: %w", err))
	}
}
