package docker_test

import (
	"encoding/json"
	"testing"

	"service-manager/internal/docker"
)

const sampleContainerList = `[
  {
    "Id": "abc123",
    "Names": ["/game-backlog"],
    "Image": "game-backlog",
    "State": "running",
    "Status": "Up 2 hours"
  },
  {
    "Id": "def456",
    "Names": ["/chore-chart"],
    "Image": "chore-chart",
    "State": "exited",
    "Status": "Exited (1) 5 minutes ago"
  }
]`

const sampleStats = `{
  "memory_stats": {
    "usage": 52428800,
    "limit": 134217728,
    "stats": {
      "cache": 4194304
    }
  }
}`

func TestUnmarshalContainerList(t *testing.T) {
	var containers []docker.ContainerSummary
	if err := json.Unmarshal([]byte(sampleContainerList), &containers); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if len(containers) != 2 {
		t.Fatalf("expected 2 containers, got %d", len(containers))
	}
	if containers[0].Name() != "game-backlog" {
		t.Errorf("Name(): got %q, want %q", containers[0].Name(), "game-backlog")
	}
	if containers[0].State != "running" {
		t.Errorf("State: got %q, want running", containers[0].State)
	}
}

func TestContainerSummaryName(t *testing.T) {
	c := docker.ContainerSummary{Names: []string{"/my-service"}}
	if c.Name() != "my-service" {
		t.Errorf("Name() should strip leading slash, got %q", c.Name())
	}
}

func TestContainerSummaryNameEmpty(t *testing.T) {
	c := docker.ContainerSummary{}
	if c.Name() != "" {
		t.Errorf("empty Names should return empty string, got %q", c.Name())
	}
}

func TestRSSNilStatsMap(t *testing.T) {
	m := docker.MemoryStats{Usage: 1024, Limit: 4096, Stats: nil}
	if got := m.RSS(); got != 1024 {
		t.Errorf("RSS() with nil Stats map = %d, want 1024", got)
	}
}

func TestUnmarshalStats(t *testing.T) {
	var stats docker.ContainerStats
	if err := json.Unmarshal([]byte(sampleStats), &stats); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if stats.MemoryStats.Usage != 52428800 {
		t.Errorf("Usage: got %d, want 52428800", stats.MemoryStats.Usage)
	}
	if stats.MemoryStats.Limit != 134217728 {
		t.Errorf("Limit: got %d, want 134217728", stats.MemoryStats.Limit)
	}
	wantRSS := uint64(52428800 - 4194304)
	if stats.MemoryStats.RSS() != wantRSS {
		t.Errorf("RSS(): got %d, want %d", stats.MemoryStats.RSS(), wantRSS)
	}
}

func TestCPUPercent(t *testing.T) {
	cases := []struct {
		name       string
		stats      docker.ContainerStats
		wantApprox float64
	}{
		{
			name: "normal usage on 4 cpus",
			stats: docker.ContainerStats{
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
			// (100M / 1000M) * 4 * 100 = 40%
			wantApprox: 40.0,
		},
		{
			name: "zero system delta returns 0",
			stats: docker.ContainerStats{
				CPUStats:    docker.CPUStats{SystemCPUUsage: 5_000_000_000, OnlineCPUs: 4},
				PreCPUStats: docker.CPUStats{SystemCPUUsage: 5_000_000_000},
			},
			wantApprox: 0,
		},
		{
			name: "zero online_cpus and empty percpu_usage returns 0",
			stats: docker.ContainerStats{
				CPUStats: docker.CPUStats{
					CPUUsage:       docker.CPUUsage{TotalUsage: 200_000_000, PercpuUsage: nil},
					SystemCPUUsage: 10_000_000_000,
					OnlineCPUs:     0,
				},
				PreCPUStats: docker.CPUStats{
					CPUUsage:       docker.CPUUsage{TotalUsage: 100_000_000},
					SystemCPUUsage: 9_000_000_000,
				},
			},
			wantApprox: 0,
		},
		{
			name: "falls back to percpu_usage length when online_cpus is 0",
			stats: docker.ContainerStats{
				CPUStats: docker.CPUStats{
					CPUUsage:       docker.CPUUsage{TotalUsage: 500_000_000, PercpuUsage: []uint64{1, 2, 3, 4}},
					SystemCPUUsage: 10_000_000_000,
				},
				PreCPUStats: docker.CPUStats{
					CPUUsage:       docker.CPUUsage{TotalUsage: 400_000_000},
					SystemCPUUsage: 9_000_000_000,
				},
			},
			// (100M / 1000M) * 4 * 100 = 40%
			wantApprox: 40.0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.stats.CPUPercent()
			if got != tc.wantApprox {
				t.Errorf("CPUPercent() = %.4f, want %.4f", got, tc.wantApprox)
			}
		})
	}
}
