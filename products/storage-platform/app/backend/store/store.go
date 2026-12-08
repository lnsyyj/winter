// Package store holds the demo's in-memory data. Adding a resource type means
// adding one file here; no handler or service needs to be rewritten.
package store

import (
	"sync"
	"time"
)

type Cluster struct {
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

type Task struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Target    string `json:"target"`
	ClusterID string `json:"cluster_id"`
	Status    string `json:"status"`
	Progress  int    `json:"progress"`
	User      string `json:"user"`
	CreatedAt string `json:"created_at"`
}

type Store struct {
	mu       sync.RWMutex
	clusters []Cluster
	tasks    []Task
}

func New() *Store {
	now := time.Now().Format("01-02 15:04")
	return &Store{
		clusters: []Cluster{
			{ID: "c-001", Name: "ceph-prod", FSID: "8f3a...", AZID: "z-north-1", Capability: "RBD", CephVersion: "17.2.6", Health: "HEALTH_OK", DriftState: "in_sync", Region: "r-north", Zone: "z-north-1", UsedPct: 78, TotalTiB: 240},
			{ID: "c-002", Name: "ceph-test", FSID: "2b7c...", AZID: "z-north-1", Capability: "RBD", CephVersion: "17.2.6", Health: "HEALTH_OK", DriftState: "in_sync", Region: "r-north", Zone: "z-north-1", UsedPct: 45, TotalTiB: 80},
			{ID: "c-003", Name: "obj-gateway", FSID: "d91e...", AZID: "z-east-1", Capability: "RGW", CephVersion: "17.2.6", Health: "HEALTH_WARN", DriftState: "in_sync", Region: "r-east", Zone: "z-east-1", UsedPct: 63, TotalTiB: 60},
			{ID: "c-004", Name: "fs-share", FSID: "a04f...", AZID: "z-east-1", Capability: "CephFS", CephVersion: "17.2.6", Health: "HEALTH_OK", DriftState: "in_sync", Region: "r-east", Zone: "z-east-1", UsedPct: 51, TotalTiB: 30},
		},
		tasks: []Task{
			{ID: "T-2841", Type: "pool.create", Target: "vol-newdata", ClusterID: "c-001", Status: "running", Progress: 68, User: "storage-01", CreatedAt: now},
			{ID: "T-2840", Type: "osd.create", Target: "pool-ceph-a", ClusterID: "c-001", Status: "success", Progress: 100, User: "admin", CreatedAt: now},
			{ID: "T-2839", Type: "cluster.sync", Target: "ceph-prod", ClusterID: "c-001", Status: "failed", Progress: 45, User: "storage-01", CreatedAt: now},
			{ID: "T-2838", Type: "cluster.import", Target: "obj-gateway", ClusterID: "c-003", Status: "success", Progress: 100, User: "admin", CreatedAt: now},
		},
	}
}

func (s *Store) Clusters(capability string) []Cluster {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Cluster, 0)
	for _, c := range s.clusters {
		if capability == "" || c.Capability == capability {
			out = append(out, c)
		}
	}
	return out
}

func (s *Store) Tasks(status string) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Task, 0)
	for _, t := range s.tasks {
		if status == "" || t.Status == status {
			out = append(out, t)
		}
	}
	return out
}

func (s *Store) RunningTaskCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for _, t := range s.tasks {
		if t.Status == "running" {
			n++
		}
	}
	return n
}
