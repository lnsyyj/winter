// Package service holds demo business logic. Handlers stay thin; new rules go
// here instead of growing the HTTP layer.
package service

import "winter-demo-api/store"

type Service struct {
	store *store.Store
}

func New(s *store.Store) *Service {
	return &Service{store: s}
}

func (s *Service) ListClusters(capability string) []store.Cluster {
	return s.store.Clusters(capability)
}

func (s *Service) ListTasks(status string) []store.Task {
	return s.store.Tasks(status)
}

func (s *Service) QueueDepth() int {
	return s.store.RunningTaskCount()
}

func (s *Service) CurrentUser() map[string]any {
	return map[string]any{
		"id": "u-001", "username": "admin", "role": "admin", "scope": "global", "source": "local",
	}
}
