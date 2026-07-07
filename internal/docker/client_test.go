package docker_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"service-manager/internal/docker"
)

// startFakeDockerSocket creates a temporary unix socket that responds to
// Docker API calls with the provided handler.
// Uses os.MkdirTemp with a short prefix to stay under macOS's 104-char socket path limit.
func startFakeDockerSocket(t *testing.T, handler http.Handler) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "dkr")
	if err != nil {
		t.Fatalf("mkdirtemp: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sockPath := filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen on unix socket: %v", err)
	}
	srv := &http.Server{Handler: handler}
	go srv.Serve(ln) //nolint:errcheck
	t.Cleanup(func() { srv.Shutdown(context.Background()) })
	return sockPath
}

func TestListContainers(t *testing.T) {
	cases := []struct {
		name      string
		handler   http.HandlerFunc
		wantErr   bool
		wantCount int
		wantFirst string
		checkFn   func(t *testing.T, got []docker.ContainerSummary)
	}{
		{
			name: "success",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("all") != "1" {
					t.Error("expected all=1 query param")
				}
				json.NewEncoder(w).Encode([]docker.ContainerSummary{
					{ID: "abc", Names: []string{"/nginx"}, State: "running", Status: "Up 1 hour", Image: "nginx:alpine", RestartCount: 7},
					{ID: "def", Names: []string{"/api"}, State: "exited", Status: "Exited (1) 3m ago", Image: "api"},
				})
			},
			wantCount: 2,
			wantFirst: "nginx",
			checkFn: func(t *testing.T, got []docker.ContainerSummary) {
				if got[0].RestartCount != 7 {
					t.Errorf("RestartCount: got %d, want 7", got[0].RestartCount)
				}
			},
		},
		{
			name: "server error returns error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "daemon error", http.StatusInternalServerError)
			},
			wantErr: true,
		},
		{
			name: "invalid JSON returns error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte("not json"))
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/v1.47/containers/json", tc.handler)
			sockPath := startFakeDockerSocket(t, mux)
			client := docker.NewClient(sockPath)

			got, err := client.ListContainers()
			if tc.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("ListContainers: %v", err)
			}
			if len(got) != tc.wantCount {
				t.Fatalf("got %d containers, want %d", len(got), tc.wantCount)
			}
			if tc.wantFirst != "" && got[0].Name() != tc.wantFirst {
				t.Errorf("got name %q, want %q", got[0].Name(), tc.wantFirst)
			}
			if tc.checkFn != nil {
				tc.checkFn(t, got)
			}
		})
	}
}

func TestGetContainerStats(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
		wantErr bool
		checkFn func(t *testing.T, s *docker.ContainerStats)
	}{
		{
			name: "success",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("stream") != "false" {
					t.Error("expected stream=false query param")
				}
				json.NewEncoder(w).Encode(docker.ContainerStats{
					MemoryStats: docker.MemoryStats{
						Usage: 20 * 1024 * 1024,
						Limit: 64 * 1024 * 1024,
						Stats: map[string]uint64{"cache": 4 * 1024 * 1024},
					},
					CPUStats: docker.CPUStats{
						CPUUsage:       docker.CPUUsage{TotalUsage: 200_000_000},
						SystemCPUUsage: 10_000_000_000,
						OnlineCPUs:     4,
					},
					PreCPUStats: docker.CPUStats{
						CPUUsage:       docker.CPUUsage{TotalUsage: 100_000_000},
						SystemCPUUsage: 9_000_000_000,
					},
				})
			},
			checkFn: func(t *testing.T, s *docker.ContainerStats) {
				if s.MemoryStats.Usage != 20*1024*1024 {
					t.Errorf("Usage: got %d, want %d", s.MemoryStats.Usage, 20*1024*1024)
				}
				if s.CPUStats.OnlineCPUs != 4 {
					t.Errorf("OnlineCPUs: got %d, want 4", s.CPUStats.OnlineCPUs)
				}
				wantCPU := 40.0
				if got := s.CPUPercent(); got != wantCPU {
					t.Errorf("CPUPercent(): got %.2f, want %.2f", got, wantCPU)
				}
			},
		},
		{
			name: "server error returns error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "daemon error", http.StatusInternalServerError)
			},
			wantErr: true,
		},
		{
			name: "invalid JSON returns error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte("not json"))
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/v1.47/containers/abc123/stats", tc.handler)
			sockPath := startFakeDockerSocket(t, mux)
			client := docker.NewClient(sockPath)

			got, err := client.GetContainerStats("abc123")
			if tc.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("GetContainerStats: %v", err)
			}
			if tc.checkFn != nil {
				tc.checkFn(t, got)
			}
		})
	}
}

func TestNewClientMissingSocket(t *testing.T) {
	client := docker.NewClient("/nonexistent/docker.sock")
	_, err := client.ListContainers()
	if err == nil {
		t.Error("expected error with nonexistent socket")
	}
}

func TestNewClientFromEnv(t *testing.T) {
	t.Setenv("DOCKER_SOCKET", "/custom/docker.sock")
	client := docker.NewClientFromEnv()
	_ = client // verify it constructs without panic
}

func TestNewClientFromEnvDefault(t *testing.T) {
	t.Setenv("DOCKER_SOCKET", "")
	client := docker.NewClientFromEnv()
	_ = client
}
