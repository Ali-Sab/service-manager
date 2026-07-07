package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"service-manager/internal/api"
	"service-manager/internal/docker"
)

type stubDockerClient struct {
	containers []docker.ContainerSummary
	stats      map[string]*docker.ContainerStats
	listErr    error
	statsErr   error
}

func (s *stubDockerClient) ListContainers() ([]docker.ContainerSummary, error) {
	return s.containers, s.listErr
}
func (s *stubDockerClient) GetContainerStats(id string) (*docker.ContainerStats, error) {
	if s.statsErr != nil {
		return nil, s.statsErr
	}
	if st, ok := s.stats[id]; ok {
		return st, nil
	}
	return &docker.ContainerStats{}, nil
}

func TestContainersHandler(t *testing.T) {
	runningContainer := docker.ContainerSummary{
		ID: "abc", Names: []string{"/nginx"}, State: "running", Status: "Up 2h", Image: "nginx:alpine", RestartCount: 3,
	}
	stoppedContainer := docker.ContainerSummary{
		ID: "def", Names: []string{"/api"}, State: "exited", Status: "Exited (1) 1m ago", Image: "api",
	}
	noNameContainer := docker.ContainerSummary{
		ID: "ghi", Names: []string{}, State: "running", Status: "Up 1h", Image: "anon",
	}

	cases := []struct {
		name           string
		method         string
		containers     []docker.ContainerSummary
		stats          map[string]*docker.ContainerStats
		statsErr       error
		listErr        error
		wantStatus     int
		check          func(t *testing.T, result []api.ContainerInfo)
	}{
		{
			name:   "running and stopped containers",
			method: http.MethodGet,
			containers: []docker.ContainerSummary{runningContainer, stoppedContainer},
			stats: map[string]*docker.ContainerStats{
				"abc": {
					MemoryStats: docker.MemoryStats{Usage: 10 * 1024 * 1024, Limit: 32 * 1024 * 1024},
					CPUStats: docker.CPUStats{
						CPUUsage:       docker.CPUUsage{TotalUsage: 200_000_000},
						SystemCPUUsage: 10_000_000_000,
						OnlineCPUs:     4,
					},
					PreCPUStats: docker.CPUStats{
						CPUUsage:       docker.CPUUsage{TotalUsage: 100_000_000},
						SystemCPUUsage: 9_000_000_000,
					},
				},
			},
			wantStatus: http.StatusOK,
			check: func(t *testing.T, result []api.ContainerInfo) {
				if len(result) != 2 {
					t.Fatalf("got %d containers, want 2", len(result))
				}
				if result[0].Name != "nginx" {
					t.Errorf("Name: got %q, want nginx", result[0].Name)
				}
				if result[0].State != "running" {
					t.Errorf("State: got %q, want running", result[0].State)
				}
				if result[0].MemoryUsageBytes == 0 {
					t.Error("expected non-zero MemoryUsageBytes for running container")
				}
				if result[0].CPUPercent == 0 {
					t.Error("expected non-zero CPUPercent for running container with stats")
				}
				if result[0].RestartCount != 3 {
					t.Errorf("RestartCount: got %d, want 3", result[0].RestartCount)
				}
				if result[1].MemoryUsageBytes != 0 {
					t.Error("stopped container should have zero MemoryUsageBytes")
				}
				if result[1].CPUPercent != 0 {
					t.Error("stopped container should have zero CPUPercent")
				}
			},
		},
		{
			name:       "stats error for running container — graceful degradation",
			method:     http.MethodGet,
			containers: []docker.ContainerSummary{runningContainer},
			statsErr:   errFake,
			wantStatus: http.StatusOK,
			check: func(t *testing.T, result []api.ContainerInfo) {
				if len(result) != 1 {
					t.Fatalf("got %d containers, want 1", len(result))
				}
				if result[0].MemoryUsageBytes != 0 {
					t.Error("MemoryUsageBytes should be 0 when stats fetch fails")
				}
				if result[0].MemoryLimitBytes != 0 {
					t.Error("MemoryLimitBytes should be 0 when stats fetch fails")
				}
				if result[0].CPUPercent != 0 {
					t.Error("CPUPercent should be 0 when stats fetch fails")
				}
			},
		},
		{
			name:       "container with empty Names",
			method:     http.MethodGet,
			containers: []docker.ContainerSummary{noNameContainer},
			wantStatus: http.StatusOK,
			check: func(t *testing.T, result []api.ContainerInfo) {
				if len(result) != 1 {
					t.Fatalf("got %d containers, want 1", len(result))
				}
				if result[0].Name != "" {
					t.Errorf("Name: got %q, want empty string", result[0].Name)
				}
			},
		},
		{
			name:       "all containers stopped — no stats fetched",
			method:     http.MethodGet,
			containers: []docker.ContainerSummary{stoppedContainer},
			wantStatus: http.StatusOK,
			check: func(t *testing.T, result []api.ContainerInfo) {
				if len(result) != 1 {
					t.Fatalf("got %d containers, want 1", len(result))
				}
				if result[0].MemoryUsageBytes != 0 || result[0].MemoryLimitBytes != 0 {
					t.Error("stopped container should have zero memory fields")
				}
			},
		},
		{
			name:       "docker list error returns 503",
			method:     http.MethodGet,
			listErr:    errFake,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "POST method returns 405",
			method:     http.MethodPost,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "DELETE method returns 405",
			method:     http.MethodDelete,
			wantStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubDockerClient{
				containers: tc.containers,
				stats:      tc.stats,
				listErr:    tc.listErr,
				statsErr:   tc.statsErr,
			}
			h := api.NewContainersHandler(stub)
			req := httptest.NewRequest(tc.method, "/api/containers", nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("status %d, want %d", w.Code, tc.wantStatus)
			}
			if tc.wantStatus == http.StatusOK {
				if ct := w.Header().Get("Content-Type"); ct != "application/json" {
					t.Errorf("Content-Type: %q, want application/json", ct)
				}
				var result []api.ContainerInfo
				if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if tc.check != nil {
					tc.check(t, result)
				}
			}
		})
	}
}
