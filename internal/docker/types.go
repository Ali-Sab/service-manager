package docker

import "strings"

// ContainerSummary is a subset of the Docker API /containers/json response.
type ContainerSummary struct {
	ID           string   `json:"Id"`
	Names        []string `json:"Names"`
	Image        string   `json:"Image"`
	State        string   `json:"State"`
	Status       string   `json:"Status"`
	RestartCount int      `json:"RestartCount"`
}

// Name returns the container name with the leading slash stripped.
func (c ContainerSummary) Name() string {
	if len(c.Names) == 0 {
		return ""
	}
	return strings.TrimPrefix(c.Names[0], "/")
}

// ContainerStats is a subset of the Docker API /containers/{id}/stats response.
type ContainerStats struct {
	MemoryStats MemoryStats `json:"memory_stats"`
	CPUStats    CPUStats    `json:"cpu_stats"`
	PreCPUStats CPUStats    `json:"precpu_stats"`
}

type MemoryStats struct {
	Usage uint64            `json:"usage"`
	Limit uint64            `json:"limit"`
	Stats map[string]uint64 `json:"stats"`
}

// RSS returns working-set memory (usage minus page cache), matching
// what `docker stats` shows.
func (m MemoryStats) RSS() uint64 {
	cache := m.Stats["cache"] // safe when Stats is nil: map lookup on nil map returns zero value
	if cache > m.Usage {
		return 0
	}
	return m.Usage - cache
}

type CPUStats struct {
	CPUUsage        CPUUsage `json:"cpu_usage"`
	SystemCPUUsage  uint64   `json:"system_cpu_usage"`
	OnlineCPUs      int      `json:"online_cpus"`
}

type CPUUsage struct {
	TotalUsage  uint64   `json:"total_usage"`
	PercpuUsage []uint64 `json:"percpu_usage"`
}

// CPUPercent returns the CPU usage percentage matching what `docker stats` shows.
func (s *ContainerStats) CPUPercent() float64 {
	cpuDelta := float64(s.CPUStats.CPUUsage.TotalUsage) - float64(s.PreCPUStats.CPUUsage.TotalUsage)
	systemDelta := float64(s.CPUStats.SystemCPUUsage) - float64(s.PreCPUStats.SystemCPUUsage)
	if systemDelta <= 0 {
		return 0
	}
	numCPUs := s.CPUStats.OnlineCPUs
	if numCPUs == 0 {
		numCPUs = len(s.CPUStats.CPUUsage.PercpuUsage)
	}
	if numCPUs == 0 {
		return 0
	}
	return (cpuDelta / systemDelta) * float64(numCPUs) * 100.0
}
